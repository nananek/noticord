package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"noticord/internal/broker"
)

func doBearerJSON(t *testing.T, mux http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// issueAppAuthCode はログイン済みセッションで /app-auth を叩き、戻り先 URL からコードを取り出す。
func issueAppAuthCode(t *testing.T, mux http.Handler, cookie *http.Cookie, state string) string {
	t.Helper()
	path := "/app-auth?redirect_uri=" + url.QueryEscape("noticord://auth") + "&state=" + url.QueryEscape(state)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("app-auth status = %d body=%s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("parse location %q: %v", loc, err)
	}
	if u.Scheme != "noticord" || u.Host != "auth" {
		t.Fatalf("unexpected redirect target: %q", loc)
	}
	if got := u.Query().Get("state"); got != state {
		t.Fatalf("state = %q, want %q", got, state)
	}
	code := u.Query().Get("code")
	if len(code) < 64 {
		t.Fatalf("code too short: %q", code)
	}
	return code
}

// exchangeAppAuthCode はコードをデバイストークンに交換する。
func exchangeAppAuthCode(t *testing.T, mux http.Handler, code, deviceName string) (token, deviceID string) {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/app-auth/exchange", map[string]string{
		"code": code, "device_name": deviceName,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("exchange status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Token    string `json:"token"`
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode exchange body %q: %v", rec.Body.String(), err)
	}
	if len(body.Token) < 64 || body.DeviceID == "" {
		t.Fatalf("unexpected exchange body: %+v", body)
	}
	return body.Token, body.DeviceID
}

func TestAppAuthCodeExchangeAndBearerAuth(t *testing.T) {
	cfg := testAdminConfig(t)
	s, mux, d := newAdminMux(t, cfg)
	s.broker = broker.New()
	cookie := loginAsAdmin(t, mux)

	code := issueAppAuthCode(t, mux, cookie, "state-123")

	// DB にはコードのハッシュだけが入る。
	var storedCode string
	if err := d.QueryRow("SELECT code_hash FROM app_auth_codes").Scan(&storedCode); err != nil {
		t.Fatal(err)
	}
	if storedCode == code || storedCode != hashToken(code) || len(storedCode) != 64 {
		t.Fatalf("stored code hash = %q (code %q)", storedCode, code)
	}

	token, deviceID := exchangeAppAuthCode(t, mux, code, "Pixel 9")
	if token == code {
		t.Fatal("device token reused the code")
	}

	// デバイストークンはハッシュだけ保存する。
	var storedHash, storedName string
	if err := d.QueryRow("SELECT token_hash, device_name FROM device_tokens WHERE id=?", deviceID).Scan(&storedHash, &storedName); err != nil {
		t.Fatal(err)
	}
	if storedHash == token || storedHash != hashToken(token) || len(storedHash) != 64 {
		t.Fatalf("stored device token hash = %q (token %q)", storedHash, token)
	}
	if storedName != "Pixel 9" {
		t.Fatalf("device_name = %q", storedName)
	}

	// Bearer で管理 API が使える。
	if rec := doBearerJSON(t, mux, http.MethodGet, "/api/channels", token, nil); rec.Code != http.StatusOK {
		t.Fatalf("bearer channels: status=%d body=%s", rec.Code, rec.Body.String())
	}
	me := doBearerJSON(t, mux, http.MethodGet, "/api/me", token, nil)
	if me.Code != http.StatusOK {
		t.Fatalf("bearer me: status=%d", me.Code)
	}
	var meBody map[string]any
	if err := json.Unmarshal(me.Body.Bytes(), &meBody); err != nil {
		t.Fatal(err)
	}
	if meBody["authed"] != true || meBody["username"] != "admin" {
		t.Fatalf("bearer me body = %v", meBody)
	}

	// SSE の経路でも Bearer が使える。
	ts := httptest.NewServer(mux)
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sse request: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("sse status=%d content-type=%q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	buf := make([]byte, 128)
	n, _ := res.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "event: ready") {
		t.Fatalf("sse first chunk = %q", string(buf[:n]))
	}

	// Bot トークン(Bot スキーム)とは混ぜない: デバイストークンは Bot API で使えない。
	if rec := doBearerJSON(t, mux, http.MethodGet, "/api/v10/users/@me", token, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bearer on bot api: status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 逆に Bot スキームは管理 API で認証されない。
	botReq := httptest.NewRequest(http.MethodGet, "/api/channels", nil)
	botReq.Header.Set("Authorization", "Bot "+token)
	botRec := httptest.NewRecorder()
	mux.ServeHTTP(botRec, botReq)
	if botRec.Code != http.StatusUnauthorized {
		t.Fatalf("bot scheme on admin api: status=%d body=%s", botRec.Code, botRec.Body.String())
	}

	// 不正な Bearer はセッション Cookie にフォールバックしない。
	req2 := httptest.NewRequest(http.MethodGet, "/api/channels", nil)
	req2.Header.Set("Authorization", "Bearer not-a-real-token")
	req2.AddCookie(cookie)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("invalid bearer with cookie: status=%d", rec2.Code)
	}

	// Bearer 認証は Cookie を使わないので CSRF の Origin / Sec-Fetch-Site 検査の対象外。
	req3 := httptest.NewRequest(http.MethodPost, "/api/groups", strings.NewReader(`{"name":"from-app"}`))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+token)
	req3.Header.Set("Origin", "https://app.example")
	req3.Header.Set("Sec-Fetch-Site", "cross-site")
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("bearer cross-origin POST: status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	// セッション認証は従来どおり拒否される。
	if rec := doJSONOrigin(t, mux, http.MethodPost, "/api/groups", map[string]string{"name": "x"}, "https://evil.example", "cross-site", cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("session cross-origin POST: status=%d", rec.Code)
	}
}

func TestAppAuthCodeSingleUseAndExpiry(t *testing.T) {
	cfg := testAdminConfig(t)
	s, mux, d := newAdminMux(t, cfg)
	now := time.Unix(1_700_000_000, 0)
	s.clock = func() time.Time { return now }
	cookie := loginAsAdmin(t, mux)

	code := issueAppAuthCode(t, mux, cookie, "s")
	exchangeAppAuthCode(t, mux, code, "phone")

	// 同じコードの再利用は 400。既存の管理 API と同じ {"error": ...} 形式。
	rec := doJSON(t, mux, http.MethodPost, "/api/app-auth/exchange", map[string]string{"code": code})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reused code: status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeJSONMap(t, rec)
	if len(body) != 1 || body["error"] != "invalid_code" {
		t.Fatalf("reused code body = %v", body)
	}

	// 期限切れ(5分)のコードは交換できない。
	expired := issueAppAuthCode(t, mux, cookie, "s2")
	now = now.Add(appAuthCodeTTL + time.Second)
	rec = doJSON(t, mux, http.MethodPost, "/api/app-auth/exchange", map[string]string{"code": expired})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expired code: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if body := decodeJSONMap(t, rec); body["error"] != "invalid_code" {
		t.Fatalf("expired code body = %v", body)
	}
	var count int
	if err := d.QueryRow("SELECT COUNT(*) FROM app_auth_codes").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("consumed/expired code rows remain: %d", count)
	}

	// 期限切れの少し前なら交換できる。
	fresh := issueAppAuthCode(t, mux, cookie, "s3")
	now = now.Add(appAuthCodeTTL - time.Second)
	exchangeAppAuthCode(t, mux, fresh, "tablet")

	// 不正なコード・空コードも 400。
	for _, bad := range []string{"", "not-a-code"} {
		rec = doJSON(t, mux, http.MethodPost, "/api/app-auth/exchange", map[string]string{"code": bad})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad code %q: status=%d body=%s", bad, rec.Code, rec.Body.String())
		}
		if body := decodeJSONMap(t, rec); body["error"] != "invalid_code" {
			t.Fatalf("bad code %q body = %v", bad, body)
		}
	}
}

func TestAppAuthRequiresLoginAndValidatesRedirect(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, d := newAdminMux(t, cfg)

	// 未ログインは通常のログイン画面へ。ログイン後に戻れるよう next に元の URL が入る。
	path := "/app-auth?redirect_uri=" + url.QueryEscape("noticord://auth") + "&state=st"
	rec := doJSON(t, mux, http.MethodGet, path, nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("unauthenticated app-auth: status=%d body=%s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/?next=") {
		t.Fatalf("login redirect location = %q", loc)
	}
	nextParam, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if got := nextParam.Query().Get("next"); got != path {
		t.Fatalf("next = %q, want %q", got, path)
	}
	var count int
	if err := d.QueryRow("SELECT COUNT(*) FROM app_auth_codes").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("code issued before login: %d", count)
	}

	// 許可されていない redirect_uri は拒否する(ログイン済みでも同じ)。
	cookie := loginAsAdmin(t, mux)
	for _, uri := range []string{
		"https://evil.example/callback",
		"noticord://evil",
		"noticord://auth/extra",
		"noticord://auth?x=1",
		"",
	} {
		p := "/app-auth?state=st"
		if uri != "" {
			p = "/app-auth?redirect_uri=" + url.QueryEscape(uri) + "&state=st"
		}
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("redirect_uri %q: status=%d body=%s", uri, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Location") != "" {
			t.Fatalf("redirect_uri %q: unexpected redirect %q", uri, rec.Header().Get("Location"))
		}
		if body := decodeJSONMap(t, rec); body["error"] != "invalid_redirect_uri" {
			t.Fatalf("redirect_uri %q body = %v", uri, body)
		}
	}
	if err := d.QueryRow("SELECT COUNT(*) FROM app_auth_codes").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("code issued for disallowed redirect_uri: %d", count)
	}

	// 長すぎる state は拒否する。
	long := strings.Repeat("s", appAuthStateMaxLen+1)
	req := httptest.NewRequest(http.MethodGet, "/app-auth?redirect_uri="+url.QueryEscape("noticord://auth")+"&state="+long, nil)
	req.AddCookie(cookie)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("long state: status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	// 未ログインでも不正な redirect_uri は 400(ログイン画面へは飛ばさない)。
	rec3 := doJSON(t, mux, http.MethodGet, "/app-auth?redirect_uri="+url.QueryEscape("https://evil.example/cb"), nil)
	if rec3.Code != http.StatusBadRequest || rec3.Header().Get("Location") != "" {
		t.Fatalf("unauthenticated bad redirect: status=%d location=%q", rec3.Code, rec3.Header().Get("Location"))
	}
}

func TestDeviceTokenRevocationAndLastUsedThrottle(t *testing.T) {
	cfg := testAdminConfig(t)
	s, mux, d := newAdminMux(t, cfg)
	now := time.Unix(1_700_000_000, 0)
	s.clock = func() time.Time { return now }
	cookie := loginAsAdmin(t, mux)

	code := issueAppAuthCode(t, mux, cookie, "s")
	token, deviceID := exchangeAppAuthCode(t, mux, code, "Laptop")

	// 認証のたびに最終利用日時が更新される。
	if rec := doBearerJSON(t, mux, http.MethodGet, "/api/channels", token, nil); rec.Code != http.StatusOK {
		t.Fatalf("bearer channels: status=%d", rec.Code)
	}
	lastUsed := func() int64 {
		t.Helper()
		var v int64
		if err := d.QueryRow("SELECT last_used_at FROM device_tokens WHERE id=?", deviceID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got := lastUsed(); got != now.Unix() {
		t.Fatalf("last_used_at = %d, want %d", got, now.Unix())
	}

	// 1時間未満の再認証では書き込まない(間引き)。
	now = now.Add(30 * time.Minute)
	if rec := doBearerJSON(t, mux, http.MethodGet, "/api/channels", token, nil); rec.Code != http.StatusOK {
		t.Fatalf("bearer channels: status=%d", rec.Code)
	}
	if got := lastUsed(); got != time.Unix(1_700_000_000, 0).Unix() {
		t.Fatalf("last_used_at written too often: %d", got)
	}
	// 1時間以上空いたら更新する。
	now = now.Add(2 * time.Hour)
	if rec := doBearerJSON(t, mux, http.MethodGet, "/api/channels", token, nil); rec.Code != http.StatusOK {
		t.Fatalf("bearer channels: status=%d", rec.Code)
	}
	if got := lastUsed(); got != now.Unix() {
		t.Fatalf("last_used_at = %d, want %d", got, now.Unix())
	}

	// セキュリティ画面用の一覧。
	list := doJSON(t, mux, http.MethodGet, "/api/device-tokens", nil, cookie)
	if list.Code != http.StatusOK {
		t.Fatalf("device list: status=%d body=%s", list.Code, list.Body.String())
	}
	var devices []map[string]any
	if err := json.Unmarshal(list.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0]["id"] != deviceID || devices[0]["device_name"] != "Laptop" {
		t.Fatalf("device list body = %v", devices)
	}
	if devices[0]["created_at"] == nil || devices[0]["last_used_at"] == nil {
		t.Fatalf("device list missing timestamps: %v", devices[0])
	}

	// 失効すると即座に使えなくなる。
	del := doJSON(t, mux, http.MethodDelete, "/api/device-tokens/"+deviceID, nil, cookie)
	if del.Code != http.StatusOK {
		t.Fatalf("revoke: status=%d body=%s", del.Code, del.Body.String())
	}
	if rec := doBearerJSON(t, mux, http.MethodGet, "/api/channels", token, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token still works: status=%d body=%s", rec.Code, rec.Body.String())
	}
	list = doJSON(t, mux, http.MethodGet, "/api/device-tokens", nil, cookie)
	if err := json.Unmarshal(list.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 0 {
		t.Fatalf("device list after revoke = %v", devices)
	}
	// 一覧・失効はセッションが無ければ使えない。
	if rec := doJSON(t, mux, http.MethodGet, "/api/device-tokens", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("device list unauthenticated: status=%d", rec.Code)
	}
	if rec := doJSON(t, mux, http.MethodDelete, "/api/device-tokens/"+deviceID, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoke unauthenticated: status=%d", rec.Code)
	}
}
