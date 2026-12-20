package main

import (
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"noticord/internal/db"
)

const (
	// アプリ認証のコードの有効期限。
	appAuthCodeTTL = 5 * time.Minute
	// state は戻り先へそのまま返す。長すぎるものは受け付けない。
	appAuthStateMaxLen = 512
	// 端末名(device_name)の上限。端末一覧の表示に使う。
	deviceNameMaxLen = 100
	// デバイストークンの最終利用日時の更新間隔。認証のたびに書き込まないよう間引く。
	deviceLastUsedInterval = time.Hour
	// デバイストークン認証をパスキー登録の ceremony へ束縛するときの接頭辞。
	// セッションの TokenHash と混ざらないようにする。
	deviceAuthBindingPrefix = "device:"
)

// appAuthRedirectTarget はアプリ認証の戻り先として許可する redirect_uri に対応する
// 戻り先を返す。戻り先はリクエストの値をそのまま使わず、許可した場合だけ
// ここで定義した定数を返す。カスタムスキームのみ許可し、将来の追加はここに足す。
func appAuthRedirectTarget(redirectURI string) (string, bool) {
	switch redirectURI {
	case "noticord://auth":
		return "noticord://auth", true
	}
	return "", false
}

// deviceAuth はデバイストークン(Bearer)の認証を解決する。
func (s *server) deviceAuth(token string) (authContext, bool) {
	now := s.now()
	dt, err := db.GetDeviceTokenByHash(s.db, hashToken(token))
	if err != nil {
		log.Printf("device token lookup: %v", err)
		return authContext{}, false
	}
	if dt == nil {
		return authContext{}, false
	}
	// 最終利用日時は1時間以上空いたときだけ更新する。
	if now.Unix()-dt.LastUsedAt >= int64(deviceLastUsedInterval.Seconds()) {
		if err := db.TouchDeviceToken(s.db, dt.ID, now); err != nil {
			log.Printf("device token touch: %v", err)
		} else {
			dt.LastUsedAt = now.Unix()
		}
	}
	return authContext{device: dt, sessionHash: deviceAuthBindingPrefix + dt.ID}, true
}

// appAuth は GET /app-auth。アプリ(ブラウザリダイレクト)認証の入口。
// 未ログインならログイン画面へ誘導し、ログイン済みなら1回限りのコードを発行して
// redirect_uri へ 302 で戻す。
func (s *server) appAuth(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirectURI := q.Get("redirect_uri")
	target, ok := appAuthRedirectTarget(redirectURI)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_redirect_uri"})
		return
	}
	state := q.Get("state")
	if len(state) > appAuthStateMaxLen {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "state_too_long"})
		return
	}
	if _, ok := s.currentAuth(r); !ok {
		// 未ログイン: 通常のログイン画面へ。ログイン後にこの flow へ戻れるよう
		// 元の URL を next に載せる。
		next := "/app-auth?" + r.URL.RawQuery
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/?next="+url.QueryEscape(next), http.StatusFound)
		return
	}
	now := s.now()
	// 期限切れのコードを掃除し、発行のたびにテーブルが増え続けないようにする。
	if _, err := db.DeleteExpiredAppAuthCodes(s.db, now); err != nil {
		log.Printf("prune app auth codes: %v", err)
	}
	code := randToken()
	if err := db.CreateAppAuthCode(s.db, hashToken(code), now, appAuthCodeTTL); err != nil {
		log.Printf("create app auth code: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	params := url.Values{}
	params.Set("code", code)
	params.Set("state", state)
	dest, err := url.Parse(target)
	if err != nil {
		log.Printf("parse app auth redirect target: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	dest.RawQuery = params.Encode()
	// コードを含む Location をキャッシュさせない。
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, dest.String(), http.StatusFound)
}

// appAuthExchange は POST /api/app-auth/exchange。1回限りのコードをデバイストークンに交換する。
// デバイストークンの平文はこの応答でだけ返す。
func (s *server) appAuthExchange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code       string `json:"code"`
		DeviceName string `json:"device_name"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	name := strings.TrimSpace(body.DeviceName)
	if len([]rune(name)) > deviceNameMaxLen {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name_too_long"})
		return
	}
	code := strings.TrimSpace(body.Code)
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_code"})
		return
	}
	now := s.now()
	ok, err := db.ConsumeAppAuthCode(s.db, hashToken(code), now)
	if err != nil {
		log.Printf("consume app auth code: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if !ok {
		// 期限切れ・使用済み・不正なコードは区別せず同じエラーにする。
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_code"})
		return
	}
	token := randToken()
	id := randToken()
	if err := db.CreateDeviceToken(s.db, db.DeviceToken{
		ID:         id,
		TokenHash:  hashToken(token),
		DeviceName: name,
		CreatedAt:  now.Unix(),
	}); err != nil {
		log.Printf("create device token: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "device_id": id})
}

type deviceTokenView struct {
	ID         string `json:"id"`
	DeviceName string `json:"device_name"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
}

// listDeviceTokens は連携済み端末の一覧を返す(セキュリティ画面用)。
func (s *server) listDeviceTokens(w http.ResponseWriter, r *http.Request) {
	ts, err := db.ListDeviceTokens(s.db)
	if err != nil {
		log.Printf("list device tokens: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	out := make([]deviceTokenView, 0, len(ts))
	for _, t := range ts {
		out = append(out, deviceTokenView{
			ID:         t.ID,
			DeviceName: t.DeviceName,
			CreatedAt:  t.CreatedAt,
			LastUsedAt: t.LastUsedAt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteDeviceToken は端末のトークンを失効させる。行を消すので即座に使えなくなる。
func (s *server) deleteDeviceToken(w http.ResponseWriter, r *http.Request) {
	if err := db.DeleteDeviceToken(s.db, r.PathValue("id")); err != nil {
		log.Printf("delete device token: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
