package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"noticord/internal/db"
	"noticord/internal/egress"
)

// PWA は外部ホストの画像を直接読み込まない(CSP の img-src は 'self' のみ)。
// Webhook の avatar_url / embed の画像 URL は、admin API が応答へ載せる時点で
// 署名付きの /api/media URL へ置き換え、サーバー側が公開アドレス宛にだけ取得して返す。
// これにより閲覧者の端末は外部・内部のどのホストにも自発的に接続しない。
const (
	mediaPath      = "/api/media"
	mediaSecretKey = "media_secret"
	mediaMaxBytes  = 8 << 20 // 8 MiB
	mediaMaxURLLen = 2048
	mediaTimeout   = 10 * time.Second
	mediaMaxFetch  = 8 // 同時取得数の上限
)

// mediaClient は外部画像の取得専用(公開アドレス宛のみ・リダイレクト不追従・時間制限つき)。
// テストが取得先を差し替えられるよう変数にしている。
var mediaClient = egress.NewClient(mediaTimeout)

var mediaSlots = make(chan struct{}, mediaMaxFetch)

// mediaKey は署名鍵を返す。初回に DB へ生成・永続化する(再起動しても既存の URL は有効)。
// 取得できない場合は nil を返し、その間は署名も検証も行わない(画像は表示されない)。
func (s *server) mediaKey() []byte {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	if s.mediaSecret == nil && s.db != nil {
		k, err := db.EnsureSecret(s.db, mediaSecretKey)
		if err != nil {
			log.Printf("media secret: %v", err)
			return nil
		}
		s.mediaSecret = k
	}
	return s.mediaSecret
}

func mediaSig(key []byte, raw string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("noticord-media-v1\n"))
	m.Write([]byte(raw))
	return m.Sum(nil)
}

// mediaURLAllowed はプロキシ対象にできる URL の形かを判定する(宛先アドレスの検査は接続時)。
func mediaURLAllowed(raw string) bool {
	if raw == "" || len(raw) > mediaMaxURLLen {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// signedMediaURL は外部画像 URL を署名付きのプロキシ URL に変換する。
// プロキシできない URL(不正な形・鍵なし)は空文字を返し、呼び出し側は画像を出さない。
func (s *server) signedMediaURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !mediaURLAllowed(raw) {
		return ""
	}
	key := s.mediaKey()
	if len(key) == 0 {
		return ""
	}
	return mediaPath + "?url=" + url.QueryEscape(raw) + "&sig=" + hex.EncodeToString(mediaSig(key, raw))
}

// embedImageFields は embed 内で画像として読み込まれる URL の場所(オブジェクト名, キー)。
var embedImageFields = [][2]string{
	{"image", "url"},
	{"thumbnail", "url"},
	{"author", "icon_url"},
	{"footer", "icon_url"},
}

// proxyEmbedImages は embeds(JSON 配列の文字列)内の画像 URL を署名付きプロキシ URL に置き換える。
// attachment:// はクライアントが添付へ解決するのでそのまま残し、それ以外でプロキシできない
// URL は取り除く。他のフィールドは変更しない。
func (s *server) proxyEmbedImages(embeds string) string {
	if embeds == "" || embeds == "[]" {
		return embeds
	}
	dec := json.NewDecoder(strings.NewReader(embeds))
	dec.UseNumber() // color などの数値を浮動小数へ丸めない
	var list []map[string]any
	if err := dec.Decode(&list); err != nil {
		return "[]"
	}
	for _, e := range list {
		for _, f := range embedImageFields {
			obj, _ := e[f[0]].(map[string]any)
			raw, present := obj[f[1]]
			if !present {
				continue
			}
			v, _ := raw.(string)
			if strings.HasPrefix(v, "attachment://") {
				continue
			}
			if p := s.signedMediaURL(v); p != "" {
				obj[f[1]] = p
			} else {
				delete(obj, f[1])
			}
		}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// getMedia は署名済みの外部画像を取得して返す。署名の無い・改竄された URL では
// 一切の外向き接続を行わない。
func (s *server) getMedia(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("url")
	got, err := hex.DecodeString(r.URL.Query().Get("sig"))
	key := s.mediaKey()
	if len(key) == 0 || err != nil || !hmac.Equal(got, mediaSig(key, raw)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !mediaURLAllowed(raw) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	select {
	case mediaSlots <- struct{}{}:
		defer func() { <-mediaSlots }()
	case <-r.Context().Done():
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, raw, nil)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp")
	resp, err := mediaClient.Do(req)
	if err != nil {
		// 取得先 URL は外部入力なので、ホストだけをクォートして記録する。
		log.Printf("media proxy: fetch failed host=%q: %v", req.URL.Host, unwrapURLError(err))
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > mediaMaxBytes {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, mediaMaxBytes+1))
	if err != nil || len(data) > mediaMaxBytes {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}

	// 上流の Content-Type は信用せず、中身から判定したラスター画像だけを返す。
	// SVG・HTML などは同一オリジンで開かれると危険なので配信しない。
	ct := http.DetectContentType(data)
	switch ct {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		http.Error(w, "not an image", http.StatusUnsupportedMediaType)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// unwrapURLError は *url.Error が抱える完全な URL を落とし、原因だけを返す。
func unwrapURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
