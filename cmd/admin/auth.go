package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"noticord/internal/auth"
	"noticord/internal/config"
	"noticord/internal/db"
)

const (
	sessionCookie  = "__Host-noticord_session"
	ceremonyCookie = "__Host-noticord_ceremony"
	sessionTTL     = 30 * 24 * time.Hour
	ceremonyTTL    = 5 * time.Minute

	maxSmallBody         = 8 << 10
	maxPasskeyVerifyBody = 128 << 10
)

type authCtxKey struct{}

type authContext struct {
	session     *db.Session
	sessionHash string
	// device はデバイストークン(Bearer)で認証した場合の端末。セッション認証なら nil。
	device *db.DeviceToken
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *server) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *server) currentSession(r *http.Request) (*db.Session, string) {
	tok := cookieValue(r, sessionCookie)
	if tok == "" {
		return nil, ""
	}
	hash := hashToken(tok)
	now := s.now()
	ses, err := db.GetSession(s.db, hash, now)
	if err != nil {
		log.Printf("session lookup: %v", err)
		return nil, ""
	}
	if ses == nil {
		return nil, ""
	}
	if err := db.TouchSession(s.db, hash, now); err != nil {
		log.Printf("session touch: %v", err)
	} else {
		ses.LastUsedAt = now.Unix()
	}
	return ses, hash
}

func (s *server) isAuthed(r *http.Request) bool {
	_, ok := s.currentAuth(r)
	return ok
}

// bearerToken は Authorization: Bearer <token> からトークンを取り出す。
// Bearer スキームでなければ found=false を返す(Bot スキームは扱わない)。
func bearerToken(r *http.Request) (token string, found bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) < 7 || !strings.EqualFold(h[:7], "Bearer ") {
		return "", false
	}
	return strings.TrimSpace(h[7:]), true
}

// currentAuth は Cookie セッションまたはデバイストークン(Bearer)で認証を解決する。
// 権限はセッションと同じ。Bearer が付いていればセッションへはフォールバックしない。
func (s *server) currentAuth(r *http.Request) (authContext, bool) {
	if tok, ok := bearerToken(r); ok {
		if tok == "" {
			return authContext{}, false
		}
		return s.deviceAuth(tok)
	}
	ses, hash := s.currentSession(r)
	if ses == nil {
		return authContext{}, false
	}
	return authContext{session: ses, sessionHash: hash}, true
}

func (s *server) protect(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ac, ok := s.currentAuth(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		ctx := context.WithValue(r.Context(), authCtxKey{}, ac)
		h(w, r.WithContext(ctx))
	})
}

// clientKey は認証済みリクエストの背後にいるクライアントを識別する。
// アプリはデバイストークン、Web はセッションで区別する。モーダルの
// ように「操作したクライアントだけ」へ届ける配信の宛先に使う。
func clientKey(ac authContext) string {
	if ac.device != nil {
		return "device:" + ac.device.ID
	}
	if ac.sessionHash != "" {
		return "session:" + ac.sessionHash
	}
	return ""
}

func clientKeyFromRequest(r *http.Request) string {
	ac, ok := authFromRequest(r)
	if !ok {
		return ""
	}
	return clientKey(ac)
}

func authFromRequest(r *http.Request) (authContext, bool) {
	v, ok := r.Context().Value(authCtxKey{}).(authContext)
	return v, ok
}

func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}

func clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *server) newSession(w http.ResponseWriter, method string) error {
	tok := randToken()
	if err := db.CreateSession(s.db, hashToken(tok), method, s.now(), sessionTTL); err != nil {
		return err
	}
	setCookie(w, sessionCookie, tok, int(sessionTTL.Seconds()))
	return nil
}

// ---- ログイン試行の全体レート制限 ----

type loginLimiter struct {
	mu          sync.Mutex
	now         func() time.Time
	failures    int
	lockedUntil time.Time
	threshold   int
	base        time.Duration
	max         time.Duration
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{now: time.Now, threshold: 5, base: 5 * time.Second, max: 60 * time.Second}
}

func (l *loginLimiter) defaults() {
	if l.now == nil {
		l.now = time.Now
	}
	if l.threshold <= 0 {
		l.threshold = 5
	}
	if l.base <= 0 {
		l.base = 5 * time.Second
	}
	if l.max <= 0 {
		l.max = 60 * time.Second
	}
}

func (l *loginLimiter) allow() (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.defaults()
	now := l.now()
	if now.Before(l.lockedUntil) {
		return l.lockedUntil.Sub(now), false
	}
	return 0, true
}

func (l *loginLimiter) fail() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.defaults()
	l.failures++
	if l.failures < l.threshold {
		return
	}
	d := l.base
	for i := 0; i < l.failures-l.threshold; i++ {
		if d >= l.max/2 {
			d = l.max
			break
		}
		d *= 2
	}
	if d > l.max {
		d = l.max
	}
	l.lockedUntil = l.now().Add(d)
}

func (l *loginLimiter) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures = 0
	l.lockedUntil = time.Time{}
}

func (s *server) getLimiter() *loginLimiter {
	s.limiterMu.Lock()
	defer s.limiterMu.Unlock()
	if s.limiter == nil {
		s.limiter = newLoginLimiter()
	}
	return s.limiter
}

func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration) {
	secs := int(math.Ceil(retryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		"error": "too_many_attempts", "retry_after": secs,
	})
}

// ---- リクエスト本文のデコード ----

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	err := json.NewDecoder(r.Body).Decode(dst)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "request_too_large"})
		} else {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		}
	}
	return err
}

func readBody(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "request_too_large"})
		} else {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		}
		return nil, err
	}
	return b, nil
}

// ---- CSRF ----

// withCSRF は状態変更 API の CSRF を検査する。
// Origin ヘッダがあれば自オリジンと一致すること、Sec-Fetch-Site があれば same-origin であることを求める。
func (s *server) withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodPut:
			// Bot API は Cookie ではなく Authorization: Bot で認証するため CSRF 検査の対象外。
			if strings.HasPrefix(r.URL.Path, "/api/v10/") {
				next.ServeHTTP(w, r)
				return
			}
			// デバイストークン(Bearer)は Cookie を使わないため CSRF 検査の対象外。
			// Origin / Sec-Fetch-Site の検査はセッション認証のときだけ行う。
			if _, ok := bearerToken(r); ok {
				next.ServeHTTP(w, r)
				return
			}
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" && !s.originAllowed(r, origin) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) originAllowed(r *http.Request, origin string) bool {
	norm, err := config.NormalizeOrigin(origin)
	if err != nil || norm == "" {
		return false
	}
	if s.cfg.Origin != "" {
		return norm == s.cfg.Origin
	}
	u, err := url.Parse(norm)
	if err != nil || r.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// ---- 認証 API ----

func (s *server) verifyCredentials(username, password string) bool {
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(s.cfg.Username)) == 1
	hash := s.cfg.PasswordHash
	if !userOK || hash == "" {
		hash = auth.DummyHash
	}
	pwOK, err := auth.VerifyPassword(password, hash)
	return userOK && err == nil && pwOK
}

func (s *server) verifyPassword(password string) bool {
	ok, err := auth.VerifyPassword(password, s.cfg.PasswordHash)
	return err == nil && ok
}

// verifyPasswordLimited はログイン済み画面でのパスワード再確認にも
// ログインと同じ試行制限をかける。失敗時は応答を書いて false を返す。
func (s *server) verifyPasswordLimited(w http.ResponseWriter, password string) bool {
	limiter := s.getLimiter()
	if retry, ok := limiter.allow(); !ok {
		writeRateLimited(w, retry)
		return false
	}
	if !s.verifyPassword(password) {
		limiter.fail()
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "invalid_password"})
		return false
	}
	return true
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	limiter := s.getLimiter()
	if retry, ok := limiter.allow(); !ok {
		writeRateLimited(w, retry)
		return
	}
	if !s.verifyCredentials(body.Username, body.Password) {
		limiter.fail()
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_credentials"})
		return
	}
	limiter.reset()
	if err := s.newSession(w, "password"); err != nil {
		log.Printf("create session: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if tok := cookieValue(r, sessionCookie); tok != "" {
		if err := db.DeleteSession(s.db, hashToken(tok)); err != nil {
			log.Printf("delete session: %v", err)
		}
	}
	clearCookie(w, sessionCookie)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	_, authed := s.currentAuth(r)
	username := ""
	if authed {
		username = s.cfg.Username
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authed":            authed,
		"username":          username,
		"lang":              s.cfg.Lang,
		"passkey_available": s.passkeyAvailable(),
		"auth_required":     true,
	})
}
