// command admin は noticord の中核プロセス。PWA 配信・管理 API(Tailscale netns 上の TCP)に
// 加え、Discord 互換の受信を UDS で listen する。DB・VAPID・Web Push 送信をすべて所有し、
// Webhook ノード(noticord-webhook)の tailscale serve は UDS 経由でこの受信口にだけ到達する。
package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"noticord/internal/broker"
	"noticord/internal/config"
	"noticord/internal/db"
	"noticord/internal/fcm"
	"noticord/internal/gateway"
	"noticord/internal/ingest"
	"noticord/internal/push"
	"noticord/web"
)

// loadConfig は環境変数を読み、起動に必要な認証設定を検証する。
func loadConfig() (config.Admin, error) {
	cfg := config.LoadAdmin()
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		os.Exit(runHashPassword(os.Stdin, os.Stdout, os.Stderr))
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if cfg.OriginRaw != "" && cfg.Origin == "" {
		log.Printf("passkeys disabled: NOTICORD_ORIGIN is invalid (expected an https origin such as https://noticord.tailnet.ts.net)")
	} else if cfg.Origin != "" && cfg.RPID == "" {
		log.Printf("passkeys disabled: NOTICORD_RP_ID is invalid for origin %s", cfg.Origin)
	}

	d, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer d.Close()

	// 期限切れのセッション・ceremony を起動時に掃除する。
	if _, err := db.DeleteExpiredSessions(d, time.Now()); err != nil {
		log.Printf("prune sessions: %v", err)
	}
	if _, err := db.DeleteExpiredCeremonies(d, time.Now()); err != nil {
		log.Printf("prune ceremonies: %v", err)
	}
	if err := db.PruneExpiredInteractions(d, time.Now().Unix()); err != nil {
		log.Printf("prune interactions: %v", err)
	}
	if _, err := db.DeleteExpiredAppAuthCodes(d, time.Now()); err != nil {
		log.Printf("prune app auth codes: %v", err)
	}

	vapid, err := db.EnsureVAPID(d, cfg.VAPIDSubject)
	if err != nil {
		log.Fatalf("ensure vapid: %v", err)
	}
	log.Printf("VAPID public key: %s", vapid.Public)

	var fcmSender *fcm.Sender
	if cfg.FCMEnabled {
		creds, err := fcm.LoadCredentials(cfg.FCMCredentials)
		if err != nil {
			log.Fatalf("fcm: %v", err)
		}
		fcmSender = fcm.New(creds, fcm.Options{ProjectID: cfg.FCMProjectID})
		log.Printf("FCM push enabled (project=%s)", fcmSender.ProjectID())
	}

	bkr := broker.New()
	hub, err := gateway.NewHub(d)
	if err != nil {
		log.Fatalf("gateway: %v", err)
	}
	s := &server{db: d, cfg: cfg, broker: bkr, gateway: hub, fcm: fcmSender}
	hub.GatewayURL = s.websocketURL

	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		log.Fatalf("static fs: %v", err)
	}
	mux := s.routes(http.FileServer(http.FS(static)))

	// Discord 互換の受信は UDS で listen する(Webhook ノードの tailscale serve が直結する唯一の接点)。
	// ここには受信ルートしか載せないので、管理 API/履歴はソケットからは触れられない。
	startIngestServer(d, cfg, bkr, hub, fcmSender)

	hs := &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("admin listening on %s (db=%s, passkeys=%v)", cfg.Listen, cfg.DBPath, cfg.PasskeyAvailable())
	log.Fatal(hs.ListenAndServe())
}

// contentSecurityPolicy は PWA(と管理 API)の応答に付ける CSP。
// 画像は同一オリジンと data: だけを許可し、Webhook 由来の外部 URL を閲覧者の
// ブラウザが自発的に取得しないようにする(外部画像は /api/media 経由でサーバーが取得する)。
// style-src の 'unsafe-inline' は index.html の <style>・style 属性のために必要。
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// withSecurityHeaders はすべての応答に CSP などのブラウザ向けの防御ヘッダを付ける。
// Referrer-Policy は、リンク先や外部リソースへ管理画面の URL を送らないためのもの。
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// routes は管理画面・管理 API のルーティングを組み立てる。
// main とテストの双方から同じ構成を検証できるよう分離している。
func (s *server) routes(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	// 認証関連
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.me)

	// アプリ認証(ブラウザリダイレクト)とデバイストークン。
	// 交換はコードそのものが資格情報なので未認証で呼べる。
	mux.HandleFunc("GET /app-auth", s.appAuth)
	mux.HandleFunc("POST /api/app-auth/exchange", s.appAuthExchange)
	mux.Handle("GET /api/device-tokens", s.protect(s.listDeviceTokens))
	mux.Handle("DELETE /api/device-tokens/{id}", s.protect(s.deleteDeviceToken))
	mux.Handle("POST /api/push/fcm/register", s.protect(s.registerFCMToken))
	mux.Handle("DELETE /api/push/fcm/register", s.protect(s.unregisterFCMToken))

	// パスキー(WebAuthn)
	mux.Handle("POST /api/passkeys/register/options", s.protect(s.passkeyRegisterOptions))
	mux.Handle("POST /api/passkeys/register/verify", s.protect(s.passkeyRegisterVerify))
	mux.HandleFunc("POST /api/passkeys/login/options", s.passkeyLoginOptions)
	mux.HandleFunc("POST /api/passkeys/login/verify", s.passkeyLoginVerify)
	mux.Handle("GET /api/passkeys", s.protect(s.listPasskeys))
	mux.Handle("PATCH /api/passkeys/{id}", s.protect(s.renamePasskey))
	mux.Handle("DELETE /api/passkeys/{id}", s.protect(s.deletePasskey))

	// 保護対象 API
	mux.Handle("GET /api/vapid-public-key", s.protect(s.vapidKey))
	mux.Handle("POST /api/subscribe", s.protect(s.subscribe))
	mux.Handle("POST /api/unsubscribe", s.protect(s.unsubscribe))
	// 添付バイトは管理画面と同じ認証境界でのみ配信する。ingest UDS には
	// この route を登録しないため、公開 Webhook URL から画像は読めない。
	mux.Handle("GET /api/attachments/{id}", s.protect(s.getAttachment))
	// Webhook 由来の外部画像は、署名済みの URL に限りサーバーが取得して中継する。
	mux.Handle("GET "+mediaPath, s.protect(s.getMedia))

	// チャンネル
	mux.Handle("GET /api/channels", s.protect(s.listChannels))
	mux.Handle("POST /api/channels", s.protect(s.createChannel))
	mux.Handle("POST /api/channels/reorder", s.protect(s.reorderChannels))
	mux.Handle("PATCH /api/channels/{id}", s.protect(s.updateChannel))
	mux.Handle("DELETE /api/channels/{id}", s.protect(s.deleteChannel))

	// チャンネルグループ
	mux.Handle("GET /api/groups", s.protect(s.listGroups))
	mux.Handle("POST /api/groups", s.protect(s.createGroup))
	mux.Handle("POST /api/groups/reorder", s.protect(s.reorderGroups))
	mux.Handle("PATCH /api/groups/{id}", s.protect(s.updateGroup))
	mux.Handle("DELETE /api/groups/{id}", s.protect(s.deleteGroup))
	mux.Handle("GET /api/channels/{id}/webhooks", s.protect(s.listChannelWebhooks))
	mux.Handle("POST /api/channels/{id}/webhooks", s.protect(s.createChannelWebhook))
	mux.Handle("GET /api/channels/{id}/messages", s.protect(s.listChannelMessages))
	mux.Handle("POST /api/channels/{id}/messages/clear", s.protect(s.clearChannelMessages))
	mux.Handle("POST /api/channels/{id}/read", s.protect(s.markChannelRead))
	mux.Handle("POST /api/channels/{id}/dismiss", s.protect(s.dismissChannel))
	mux.Handle("POST /api/channels/{id}/archive", s.protect(s.archiveChannelRead))

	// Webhook / メッセージ単体操作
	mux.Handle("DELETE /api/tokens/{id}", s.protect(s.deleteToken))
	mux.Handle("DELETE /api/messages/{id}", s.protect(s.deleteMessage))
	mux.Handle("POST /api/messages/{id}/read", s.protect(s.markMessageRead))
	mux.Handle("POST /api/messages/{id}/unread", s.protect(s.markMessageUnread))
	mux.Handle("POST /api/test", s.protect(s.testPush))

	// 開いている画面へのリアルタイム配信(SSE)
	mux.Handle("GET /api/events", s.protect(s.events))

	// Discord 互換 Bot API / Gateway
	gatewayHandler := func(w http.ResponseWriter, r *http.Request) {
		h := s.botHub()
		if h == nil {
			http.Error(w, "gateway unavailable", http.StatusServiceUnavailable)
			return
		}
		h.ServeWS(w, r)
	}
	mux.HandleFunc("GET /gateway", gatewayHandler)
	// discordgo は Gateway の URL の末尾にスラッシュを足して接続するため、
	// 末尾スラッシュ付きのパスでも受け付ける。
	mux.HandleFunc("GET /gateway/", gatewayHandler)
	botAPI := s.botAPIHandler()
	for _, method := range []string{"GET", "POST", "PATCH", "DELETE", "PUT"} {
		mux.Handle(method+" /api/v10/", botAPI)
	}
	mux.Handle("GET /api/bot", s.protect(s.getBotInfo))
	mux.Handle("POST /api/bot/token", s.protect(s.issueBotToken))
	mux.Handle("DELETE /api/bot/token", s.protect(s.revokeBotToken))
	mux.Handle("GET /api/bots", s.protect(s.listBots))
	mux.Handle("POST /api/bots", s.protect(s.createBot))
	mux.Handle("PATCH /api/bots/{id}", s.protect(s.renameBot))
	mux.Handle("POST /api/bots/{id}/token", s.protect(s.issueBotTokenFor))
	mux.Handle("DELETE /api/bots/{id}", s.protect(s.deleteBot))
	mux.Handle("POST /api/messages/{id}/interact", s.protect(s.interactMessage))
	mux.Handle("POST /api/interactions/{id}/submit", s.protect(s.submitModal))

	// PWA 静的ファイル
	mux.Handle("GET /", static)

	return withSecurityHeaders(s.withCSRF(mux))
}

// startIngestServer は受信専用ハンドラを UDS で公開する。
func startIngestServer(d *sql.DB, cfg config.Admin, bkr *broker.Broker, hub *gateway.Hub, fcmSender *fcm.Sender) {
	if err := os.MkdirAll(filepath.Dir(cfg.IngestSocket), 0o770); err != nil {
		log.Fatalf("ingest socket dir: %v", err)
	}
	// 前回の残骸を掃除してから listen する。
	_ = os.Remove(cfg.IngestSocket)
	ln, err := net.Listen("unix", cfg.IngestSocket)
	if err != nil {
		log.Fatalf("ingest listen: %v", err)
	}
	// Webhook ノードの tailscaled(root)が connect できるよう所有者+グループに rw を与える。
	if err := os.Chmod(cfg.IngestSocket, 0o660); err != nil {
		log.Printf("chmod socket: %v", err)
	}

	h := &ingest.Handler{DB: d, KeepMessages: cfg.KeepMessages, Debug: cfg.Debug, Broker: bkr, FCM: fcmSender}
	if hub != nil {
		h.OnEvent = func(kind string, m db.Message) {
			switch kind {
			case "message":
				hub.DispatchMessageCreate(&m)
			case "update":
				hub.DispatchMessageUpdate(&m)
			case "delete":
				hub.DispatchMessageDelete(&m)
			}
		}
	}
	imux := http.NewServeMux()
	h.Routes(imux)
	isrv := &http.Server{Handler: imux, ReadHeaderTimeout: 10 * time.Second}

	go func() {
		log.Printf("ingest listening on unix:%s", cfg.IngestSocket)
		if err := isrv.Serve(ln); err != nil {
			log.Fatalf("ingest serve: %v", err)
		}
	}()
}

type server struct {
	db     *sql.DB
	cfg    config.Admin
	broker *broker.Broker
	fcm    *fcm.Sender // FCM が無効なら nil

	// テストで時刻を進めるための差し替え可能な時計(nil なら time.Now)。
	clock func() time.Time

	limiterMu sync.Mutex
	limiter   *loginLimiter

	waMu  sync.Mutex
	wa    *webauthn.WebAuthn
	waErr error

	mediaMu     sync.Mutex
	mediaSecret []byte // /api/media の署名鍵(初回利用時に DB から読み込む)

	gateway *gateway.Hub
	hubOnce sync.Once
}

// botHub は Bot 用 Gateway Hub を返す。テスト等で main を通らずに
// server を組み立てた場合も、初回利用時に DB から作る。
func (s *server) botHub() *gateway.Hub {
	s.hubOnce.Do(func() {
		if s.gateway != nil || s.db == nil {
			return
		}
		h, err := gateway.NewHub(s.db)
		if err != nil {
			log.Printf("gateway: %v", err)
			return
		}
		h.GatewayURL = s.websocketURL
		s.gateway = h
	})
	return s.gateway
}

// ---- Web Push 購読 ----

func (s *server) vapidKey(w http.ResponseWriter, r *http.Request) {
	v, err := db.LoadVAPID(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "vapid"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": v.Public})
}

// maxSubscribeBody は購読登録リクエストの本文サイズ上限(実際の購読 JSON は 1 KiB 前後)。
const maxSubscribeBody = 16 << 10

func (s *server) subscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxSubscribeBody)).Decode(&body); err != nil || body.Endpoint == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad subscription"})
		return
	}
	// 購読 endpoint は admin プロセスが後で POST する宛先になる。Web Push サービスとして
	// 妥当なものだけを保存する(内部宛先への送信=SSRF の足場にさせない)。
	if err := push.ValidateEndpoint(body.Endpoint); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := db.AddSubscription(s.db, body.Endpoint, body.Keys.P256dh, body.Keys.Auth); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Endpoint == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
		return
	}
	if err := db.DeleteSubscriptionByEndpoint(s.db, body.Endpoint); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- トークン管理 ----

type tokenView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
}

func (s *server) toView(t db.Token) tokenView {
	base := s.cfg.PublicURL
	if base == "" {
		base = "<NOTICORD_PUBLIC_URL>"
	}
	return tokenView{
		ID:         t.ID,
		Name:       t.Name,
		URL:        base + "/api/webhooks/" + t.ID + "/" + t.Token,
		CreatedAt:  t.CreatedAt,
		LastUsedAt: t.LastUsedAt,
	}
}

// ---- チャンネル ----

func (s *server) listChannels(w http.ResponseWriter, r *http.Request) {
	cs, err := db.ListChannels(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if cs == nil {
		cs = []db.Channel{}
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *server) createChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Topic string `json:"topic"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	name := normalizeChannelName(body.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "チャンネル名を入力してください"})
		return
	}
	c, err := db.CreateChannel(s.db, name, strings.TrimSpace(body.Topic))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// Webhook 専用コンセプト: チャンネル作成と同時に Webhook を1つ自動発行し、
	// 払い出し URL をその場で返す(クライアントは即コピーできる)。
	tok, err := db.CreateToken(s.db, c.ID, name)
	var webhook *tokenView
	if err != nil {
		log.Printf("auto-create webhook for channel %s: %v", c.ID, err)
	} else {
		tv := s.toView(tok)
		webhook = &tv
	}
	writeJSON(w, http.StatusOK, map[string]any{"channel": c, "webhook": webhook})
}

func (s *server) reorderChannels(w http.ResponseWriter, r *http.Request) {
	// 後方互換: 旧 {order:[id...]} はグループ未指定の並び替えとして受ける。
	// 新形式 {layout:[{id,group_id}...]} はグループ所属も一括更新する。
	var body struct {
		Order  []string        `json:"order"`
		Layout []db.LayoutItem `json:"layout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad order"})
		return
	}
	items := body.Layout
	if len(items) == 0 {
		for _, id := range body.Order {
			items = append(items, db.LayoutItem{ID: id})
		}
	}
	if len(items) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad order"})
		return
	}
	if err := db.SetChannelLayout(s.db, items); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) updateChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := db.GetChannel(s.db, id)
	if err != nil || ch == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "channel not found"})
		return
	}
	// すべて任意項目。指定された項目だけ現在値に上書きする。
	var body struct {
		Name    *string `json:"name"`
		Topic   *string `json:"topic"`
		GroupID *string `json:"group_id"`
		Notify  *bool   `json:"notify"`
		Sound   *bool   `json:"sound"`
		Badge   *bool   `json:"badge"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	upd := *ch
	if body.Name != nil {
		if n := normalizeChannelName(*body.Name); n != "" {
			upd.Name = n
		}
	}
	if body.Topic != nil {
		upd.Topic = strings.TrimSpace(*body.Topic)
	}
	if body.GroupID != nil {
		upd.GroupID = *body.GroupID
	}
	if body.Notify != nil {
		upd.Notify = *body.Notify
	}
	if body.Sound != nil {
		upd.Sound = *body.Sound
	}
	if body.Badge != nil {
		upd.Badge = *body.Badge
	}
	if err := db.UpdateChannel(s.db, upd); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	c, _ := db.GetChannel(s.db, id)
	writeJSON(w, http.StatusOK, c)
}

func (s *server) deleteChannel(w http.ResponseWriter, r *http.Request) {
	// 常に最低1チャンネルは残す。
	n, err := db.CountChannels(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if n <= 1 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "最後のチャンネルは削除できません"})
		return
	}
	id := r.PathValue("id")
	s.dismissChannelNotifications(id)
	if err := db.DeleteChannel(s.db, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- チャンネルグループ ----

func (s *server) listGroups(w http.ResponseWriter, r *http.Request) {
	gs, err := db.ListGroups(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if gs == nil {
		gs = []db.Group{}
	}
	writeJSON(w, http.StatusOK, gs)
}

func (s *server) createGroup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "グループ名を入力してください"})
		return
	}
	g, err := db.CreateGroup(s.db, name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *server) updateGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, err := db.GetGroup(s.db, id)
	if err != nil || g == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "group not found"})
		return
	}
	var body struct {
		Name      *string `json:"name"`
		Collapsed *bool   `json:"collapsed"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	name, collapsed := g.Name, g.Collapsed
	if body.Name != nil {
		if n := strings.TrimSpace(*body.Name); n != "" {
			name = n
		}
	}
	if body.Collapsed != nil {
		collapsed = *body.Collapsed
	}
	if err := db.UpdateGroup(s.db, id, name, collapsed); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	g, _ = db.GetGroup(s.db, id)
	writeJSON(w, http.StatusOK, g)
}

func (s *server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := db.DeleteGroup(s.db, r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) reorderGroups(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Order []string `json:"order"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Order) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad order"})
		return
	}
	if err := db.ReorderGroups(s.db, body.Order); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// normalizeChannelName は Discord 風に小文字化し、空白を - に、許可外文字を除去する。
func normalizeChannelName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "#")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// ---- Webhook(チャンネル配下) ----

func (s *server) listChannelWebhooks(w http.ResponseWriter, r *http.Request) {
	ts, err := db.ListTokensByChannel(s.db, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	out := make([]tokenView, 0, len(ts))
	for _, t := range ts {
		out = append(out, s.toView(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createChannelWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := db.GetChannel(s.db, id)
	if err != nil || ch == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "channel not found"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	t, err := db.CreateToken(s.db, id, strings.TrimSpace(body.Name))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.toView(t))
}

func (s *server) deleteToken(w http.ResponseWriter, r *http.Request) {
	if err := db.DeleteToken(s.db, r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- 履歴 ----

func (s *server) listChannelMessages(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ms, err := db.ListMessagesByChannel(s.db, r.PathValue("id"), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	views := make([]db.Message, 0, len(ms))
	for _, m := range ms {
		views = append(views, s.messageView(m))
	}
	writeJSON(w, http.StatusOK, views)
}

// messageView adds the authenticated, same-origin image URL only at the admin
// boundary. db.Attachment intentionally never persists this derived URL.
// Webhook 由来の外部画像 URL(avatar・embed の画像)も、この境界で署名付きの
// /api/media URL へ置き換える。DB には送信者が与えた元の値を保持する。
func (s *server) messageView(m db.Message) db.Message {
	view := m
	view.Avatar = s.signedMediaURL(m.Avatar)
	view.Embeds = s.proxyEmbedImages(m.Embeds)
	view.Attachments = make([]db.Attachment, len(m.Attachments))
	for i, a := range m.Attachments {
		a.Data = nil
		a.URL = "/api/attachments/" + strconv.FormatInt(a.ID, 10)
		view.Attachments[i] = a
	}
	return view
}

func (s *server) getAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	a, err := db.GetAttachment(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if a == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(a.Data)
}

func (s *server) deleteMessage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad id"})
		return
	}
	m, _ := db.GetMessage(s.db, id)
	if err := db.DeleteMessage(s.db, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if m != nil {
		if s.broker != nil {
			s.broker.Publish(broker.Event{Type: "delete", ChannelID: m.ChannelID, Data: map[string]any{"id": strconv.FormatInt(m.ID, 10)}})
		}
		if h := s.botHub(); h != nil {
			h.DispatchMessageDelete(m)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) clearChannelMessages(w http.ResponseWriter, r *http.Request) {
	if err := db.ClearMessagesByChannel(s.db, r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- テスト送信 ----

func (s *server) testPush(w http.ResponseWriter, r *http.Request) {
	v, err := db.LoadVAPID(s.db)
	if err != nil || v.Public == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "vapid not ready"})
		return
	}
	subs, err := db.ListSubscriptions(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	sent := 0
	// デバイスごとの送信結果(ホスト+ステータス)を返し、UI で切り分けできるようにする。
	results := make([]map[string]any, 0, len(subs))
	for _, res := range push.New(v, s.cfg.Debug).SendAll(subs, push.Notification{
		Title: "noticord",
		Body:  "テスト通知です 🔔",
		URL:   "/",
		Tag:   "noticord-test",
	}) {
		sub, status, err := res.Sub, res.Status, res.Err
		host := push.EndpointHost(sub.Endpoint)
		r := map[string]any{"host": host, "id": sub.ID}
		if err != nil {
			r["error"] = err.Error()
			if s.cfg.Debug {
				log.Printf("[debug] test push error host=%s id=%d err=%v", host, sub.ID, err)
			}
			results = append(results, r)
			continue
		}
		r["status"] = status
		if s.cfg.Debug {
			log.Printf("[debug] test push host=%s id=%d status=%d", host, sub.ID, status)
		}
		if status == http.StatusNotFound || status == http.StatusGone {
			_ = db.DeleteSubscriptionByEndpoint(s.db, sub.Endpoint)
			r["pruned"] = true
		} else if status < 400 {
			sent++
		}
		results = append(results, r)
	}
	fcmSent, fcmDevices := 0, 0
	if s.fcm != nil {
		regs, err := db.ListFCMTokens(s.db)
		if err != nil {
			log.Printf("test push: list fcm tokens: %v", err)
		} else {
			fcmDevices = len(regs)
			var dataOnly, legacy []string
			for _, reg := range regs {
				if reg.DataOnly {
					dataOnly = append(dataOnly, reg.Token)
				} else {
					legacy = append(legacy, reg.Token)
				}
			}
			send := func(tokens []string, msg fcm.Message) {
				if len(tokens) == 0 {
					return
				}
				for _, res := range s.fcm.Send(r.Context(), tokens, msg) {
					if res.Unregistered {
						_ = db.DeleteFCMTokenByValue(s.db, res.Token)
					}
					if res.Err == nil && res.Status < 400 {
						fcmSent++
					}
				}
			}
			// data-only 対応端末はローカル通知経路(通知 ON/OFF・音設定に従う)へ送る。
			send(dataOnly, fcm.Message{
				Title: "noticord",
				Body:  "テスト通知です 🔔",
				Data: map[string]string{
					"type":       "message",
					"channel_id": "noticord-test",
					"url":        "/?c=noticord-test",
				},
				DataOnly:    true,
				CollapseKey: "noticord-test",
			})
			send(legacy, fcm.Message{
				Title: "noticord",
				Body:  "テスト通知です 🔔",
				Data:  map[string]string{"url": "/", "tag": "noticord-test"},
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sent": sent, "subscriptions": len(subs), "results": results,
		"fcm_sent": fcmSent, "fcm_devices": fcmDevices,
	})
}

// ---- SSE(リアルタイム配信) ----

// events は Server-Sent Events で受信メッセージを開いている画面へ流す。
// eventForClient は broker イベントをその接続へ届けてよいかを返す。
// Target が空のイベントは全接続へ届ける。
func eventForClient(ev broker.Event, clientKey string) bool {
	return ev.Target == "" || ev.Target == clientKey
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // プロキシのバッファリング抑止

	ch, cancel := s.broker.Subscribe()
	defer cancel()
	client := clientKeyFromRequest(r)

	// 接続確立を即通知(EventSource の onopen を発火させる)。
	w.Write([]byte("event: ready\ndata: {}\n\n"))
	flusher.Flush()

	ctx := r.Context()
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case ev, alive := <-ch:
			if !alive {
				return
			}
			if !eventForClient(ev, client) {
				continue
			}
			switch m := ev.Data.(type) {
			case db.Message:
				ev.Data = s.messageView(m)
			case *db.Message:
				if m != nil {
					ev.Data = s.messageView(*m)
				}
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			// 種別はデフォルトの message イベントに乗せ、データ内の type で振り分ける
			// (event: 付きの名前付きイベントにすると 'message' リスナーに届かないため)。
			if _, err := w.Write([]byte("data: " + string(b) + "\n\n")); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			// アイドル接続維持用のコメント行(プロキシのタイムアウト回避)。
			if _, err := w.Write([]byte(": keepalive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// ---- ユーティリティ ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func randToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}
