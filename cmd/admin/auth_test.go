package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noticord/internal/db"
)

func loginAsAdmin(t *testing.T, mux http.Handler) *http.Cookie {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "correct horse battery staple",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	c := recorderCookie(rec, sessionCookie)
	if c == nil || c.Value == "" {
		t.Fatal("login did not set session cookie")
	}
	return c
}

func TestLoadConfigFailsClosed(t *testing.T) {
	t.Setenv("NOTICORD_ADMIN_USERNAME", "admin")
	t.Setenv("NOTICORD_ADMIN_PASSWORD_HASH", testAdminHash(t))
	t.Setenv("NOTICORD_ADMIN_PASSWORD", "")
	if _, err := loadConfig(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	t.Setenv("NOTICORD_ADMIN_PASSWORD", "legacy-plaintext")
	_, err := loadConfig()
	if err == nil || !strings.Contains(err.Error(), "hash-password") || !strings.Contains(err.Error(), "NOTICORD_ADMIN_PASSWORD_HASH") {
		t.Fatalf("legacy password error = %v", err)
	}

	t.Setenv("NOTICORD_ADMIN_PASSWORD", "")
	t.Setenv("NOTICORD_ADMIN_PASSWORD_HASH", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("missing password hash accepted")
	}
	t.Setenv("NOTICORD_ADMIN_PASSWORD_HASH", testAdminHash(t))
	t.Setenv("NOTICORD_ADMIN_USERNAME", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("missing username accepted")
	}
}

func TestLoginSuccessFailureAndSessionCookie(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, d := newAdminMux(t, cfg)

	// 未認証の保護 API は 401。
	if rec := doJSON(t, mux, http.MethodGet, "/api/channels", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated channels: %d", rec.Code)
	}

	// ユーザー名違いとパスワード違いは同じエラーを返す。
	wrongUser := doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "not-admin", "password": "wrong",
	})
	wrongPass := doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "wrong",
	})
	if wrongUser.Code != http.StatusUnauthorized || wrongPass.Code != http.StatusUnauthorized {
		t.Fatalf("wrong creds status: user=%d pass=%d", wrongUser.Code, wrongPass.Code)
	}
	if wrongUser.Body.String() != wrongPass.Body.String() {
		t.Fatalf("error differs by username: %q vs %q", wrongUser.Body.String(), wrongPass.Body.String())
	}
	if !strings.Contains(wrongUser.Body.String(), "invalid_credentials") {
		t.Fatalf("unexpected error body: %s", wrongUser.Body.String())
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "correct horse battery staple",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	c := recorderCookie(rec, sessionCookie)
	if c == nil || c.Value == "" {
		t.Fatal("session cookie missing")
	}
	if !strings.HasPrefix(c.Name, "__Host-") || !c.HttpOnly || !c.Secure || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 {
		t.Fatalf("unexpected session cookie attributes: %+v", c)
	}
	// DB にはトークンそのものではなく SHA-256 ハッシュだけが入る。
	var stored string
	var method string
	if err := d.QueryRow("SELECT token_hash, auth_method FROM sessions").Scan(&stored, &method); err != nil {
		t.Fatal(err)
	}
	if stored == c.Value || stored != hashToken(c.Value) || len(stored) != 64 {
		t.Fatalf("stored session token_hash = %q (cookie %q)", stored, c.Value)
	}
	if method != "password" {
		t.Fatalf("auth_method = %q", method)
	}

	me := doJSON(t, mux, http.MethodGet, "/api/me", nil, c)
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d", me.Code)
	}
	var meBody map[string]any
	if err := json.Unmarshal(me.Body.Bytes(), &meBody); err != nil {
		t.Fatal(err)
	}
	if meBody["authed"] != true || meBody["username"] != "admin" || meBody["lang"] != "en" {
		t.Fatalf("me body = %v", meBody)
	}
	if meBody["passkey_available"] != true {
		t.Fatalf("passkey_available = %v", meBody["passkey_available"])
	}

	if rec := doJSON(t, mux, http.MethodGet, "/api/channels", nil, c); rec.Code != http.StatusOK {
		t.Fatalf("authenticated channels: %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLoginRateLimitAndReset(t *testing.T) {
	cfg := testAdminConfig(t)
	s, mux, _ := newAdminMux(t, cfg)
	fakeNow := time.Unix(1_000_000, 0)
	lim := &loginLimiter{
		now:       func() time.Time { return fakeNow },
		threshold: 3,
		base:      time.Minute,
		max:       5 * time.Minute,
	}
	s.limiter = lim

	wrong := map[string]string{"username": "admin", "password": "nope"}
	for i := 0; i < 3; i++ {
		if rec := doJSON(t, mux, http.MethodPost, "/api/login", wrong); rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d: status %d", i+1, rec.Code)
		}
	}
	// ロック中の正しいパスワードも 429 で止まる。
	rec := doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "correct horse battery staple",
	})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("locked login: status=%d retry=%q body=%s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "too_many_attempts") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	// 上限を超えてもロックは max で頭打ち。
	lim.fail()
	lim.fail()
	if d, ok := lim.allow(); ok || d > lim.max {
		t.Fatalf("limiter did not cap lock: ok=%v wait=%v", ok, d)
	}
	// 時間が経過すれば再挑戦でき、成功でリセットされる。
	fakeNow = fakeNow.Add(lim.max + time.Second)
	rec = doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "correct horse battery staple",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login after lock: status=%d body=%s", rec.Code, rec.Body.String())
	}
	fakeNow = fakeNow.Add(time.Second)
	if rec := doJSON(t, mux, http.MethodPost, "/api/login", wrong); rec.Code != http.StatusUnauthorized {
		t.Fatalf("failure after reset: status=%d (want 401, not locked)", rec.Code)
	}
}

func TestSessionPersistsAcrossRestart(t *testing.T) {
	cfg := testAdminConfig(t)
	path := filepath.Join(t.TempDir(), "persist.db")
	d1, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s1 := &server{db: d1, cfg: cfg}
	mux1 := s1.routes(http.NotFoundHandler())
	cookie := loginAsAdmin(t, mux1)
	d1.Close()

	d2, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d2.Close() })
	s2 := &server{db: d2, cfg: cfg}
	mux2 := s2.routes(http.NotFoundHandler())
	me := doJSON(t, mux2, http.MethodGet, "/api/me", nil, cookie)
	var body map[string]any
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["authed"] != true {
		t.Fatalf("session did not survive restart: %v", body)
	}
}

func TestSessionExpiryCleanupAndLogout(t *testing.T) {
	cfg := testAdminConfig(t)
	s, mux, d := newAdminMux(t, cfg)
	now := time.Now()
	s.clock = func() time.Time { return now }

	cookie := loginAsAdmin(t, mux)
	// 認証で最終利用時刻が更新される。
	now = now.Add(10 * time.Minute)
	if rec := doJSON(t, mux, http.MethodGet, "/api/me", nil, cookie); rec.Code != http.StatusOK {
		t.Fatalf("me status = %d", rec.Code)
	}
	var lastUsed, expires int64
	if err := d.QueryRow("SELECT last_used_at, expires_at FROM sessions WHERE token_hash=?", hashToken(cookie.Value)).Scan(&lastUsed, &expires); err != nil {
		t.Fatal(err)
	}
	if lastUsed != now.Unix() {
		t.Fatalf("last_used_at = %d, want %d", lastUsed, now.Unix())
	}

	// 有効期限切れは 401 になり、行も掃除される。
	now = time.Unix(expires, 0).Add(time.Second)
	me := doJSON(t, mux, http.MethodGet, "/api/me", nil, cookie)
	var body map[string]any
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["authed"] != false {
		t.Fatalf("expired session still authenticated: %v", body)
	}
	if rec := doJSON(t, mux, http.MethodGet, "/api/channels", nil, cookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired protected request: %d", rec.Code)
	}
	var count int
	if err := d.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expired session row remains: %d", count)
	}

	// ログアウトはサーバー側でも失効させる。
	cookie = loginAsAdmin(t, mux)
	rec := doJSON(t, mux, http.MethodPost, "/api/logout", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d", rec.Code)
	}
	cleared := recorderCookie(rec, sessionCookie)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("logout did not clear cookie: %+v", cleared)
	}
	if rec := doJSON(t, mux, http.MethodGet, "/api/channels", nil, cookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("logged-out session still works: %d", rec.Code)
	}
	if err := d.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("logout left session row: %d", count)
	}
}

func TestCSRFProtection(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, _ := newAdminMux(t, cfg)
	// login itself is also CSRF checked when Origin is present.
	if rec := doJSONOrigin(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "correct horse battery staple",
	}, "https://evil.example", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin login: %d", rec.Code)
	}
	cookie := loginAsAdmin(t, mux)

	// Origin 不一致は拒否。
	rec := doJSONOrigin(t, mux, http.MethodPost, "/api/groups", map[string]string{"name": "x"}, "https://evil.example", "")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "csrf") {
		t.Fatalf("cross-origin POST: %d %s", rec.Code, rec.Body.String())
	}
	// Sec-Fetch-Site が same-origin 以外は拒否。
	rec = doJSONOrigin(t, mux, http.MethodPost, "/api/groups", map[string]string{"name": "x"}, cfg.Origin, "cross-site")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST: %d", rec.Code)
	}
	// 同一オリジンは通る。
	rec = doJSONOrigin(t, mux, http.MethodPost, "/api/groups", map[string]string{"name": "same"}, cfg.Origin, "same-origin", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin POST: %d %s", rec.Code, rec.Body.String())
	}
	// ヘッダの無いクライアント(既存テスト/CLI)は通る。
	rec = doJSON(t, mux, http.MethodPost, "/api/groups", map[string]string{"name": "plain"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("headerless POST: %d %s", rec.Code, rec.Body.String())
	}
}

func doJSONOrigin(t *testing.T, mux http.Handler, method, path string, body any, origin, fetchSite string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(mustJSON(t, body)))
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		req.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAuthRequestBodyLimit(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, _ := newAdminMux(t, cfg)
	big := strings.Repeat("a", maxSmallBody+100)
	rec := doJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": big,
	})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized login body: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
