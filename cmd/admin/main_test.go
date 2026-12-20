package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"noticord/internal/config"
	"noticord/internal/db"
	"noticord/internal/ingest"
	"noticord/web"
)

func TestAttachmentAPIIsAuthenticatedAndNotOnIngestMux(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	_, attachments, err := db.AddMessageWithAttachments(d, db.Message{
		ChannelID: "channel", Username: "test", Embeds: "[]", Raw: "{}",
	}, []db.Attachment{{
		Filename: "pixel.png", ContentType: "image/png", Size: 8,
		Data: []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a},
	}})
	if err != nil || len(attachments) != 1 {
		t.Fatalf("add attachment: %v, %v", attachments, err)
	}

	d2 := d
	s := &server{db: d2, cfg: config.Admin{}}
	adminMux := http.NewServeMux()
	adminMux.Handle("GET /api/attachments/{id}", s.protect(s.getAttachment))
	path := "/api/attachments/" + strconv.FormatInt(attachments[0].ID, 10)

	unauth := httptest.NewRecorder()
	adminMux.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, path, nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated attachment: got %d", unauth.Code)
	}

	cookie, _ := createTestSession(t, d)
	authReq := requestWithCookie(httptest.NewRequest(http.MethodGet, path, nil), cookie)
	auth := httptest.NewRecorder()
	adminMux.ServeHTTP(auth, authReq)
	if auth.Code != http.StatusOK || auth.Header().Get("Content-Type") != "image/png" || auth.Header().Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(auth.Body.Bytes(), attachmentsBytes()) {
		t.Fatalf("attachment response: status=%d headers=%v body=%x", auth.Code, auth.Header(), auth.Body.Bytes())
	}

	ingestMux := http.NewServeMux()
	(&ingest.Handler{DB: d}).Routes(ingestMux)
	public := httptest.NewRecorder()
	ingestMux.ServeHTTP(public, httptest.NewRequest(http.MethodGet, path, nil))
	if public.Code != http.StatusNotFound {
		t.Fatalf("ingest unexpectedly exposes attachment: got %d", public.Code)
	}
}

func attachmentsBytes() []byte {
	return []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
}

// TestSubscribeRejectsUnsafeEndpoints は、購読先として許可されない endpoint を
// 登録させないことを検証する。
func TestSubscribeRejectsUnsafeEndpoints(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s := &server{db: d, cfg: config.Admin{}}

	for _, endpoint := range []string{
		"http://127.0.0.1/hook",
		"https://127.0.0.1/hook",
		"http://10.0.0.1/hook",
		"http://push.example.com/hook",
	} {
		t.Run(endpoint, func(t *testing.T) {
			body := `{"endpoint":"` + endpoint + `","keys":{"p256dh":"p","auth":"a"}}`
			rec := httptest.NewRecorder()
			s.subscribe(rec, httptest.NewRequest(http.MethodPost, "/api/subscribe", strings.NewReader(body)))
			if rec.Code < 400 {
				t.Errorf("endpoint %q was accepted (status %d); it must be rejected", endpoint, rec.Code)
			}
		})
	}

	subs, err := db.ListSubscriptions(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 0 {
		t.Fatalf("unsafe endpoints were stored: %d subscription(s)", len(subs))
	}
}

// imageSourcesRestricted は CSP の img-src(無ければ default-src)が
// 同一オリジン以外の画像読み込みを許可していないかを判定する。
func imageSourcesRestricted(csp string) bool {
	directive := ""
	for _, part := range strings.Split(csp, ";") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "img-src":
			directive = strings.Join(fields[1:], " ")
		case "default-src":
			if directive == "" {
				directive = strings.Join(fields[1:], " ")
			}
		}
	}
	if directive == "" {
		return false
	}
	for _, src := range strings.Fields(directive) {
		switch strings.ToLower(src) {
		case "'self'", "'none'", "data:", "blob:":
		default:
			return false
		}
	}
	return true
}

// TestAdminCSPRestrictsImageSources は、PWA の応答が画像の読み込み先を
// 同一オリジン等に制限する CSP を伴うことを検証する。
func TestAdminCSPRestrictsImageSources(t *testing.T) {
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		t.Fatal(err)
	}
	mux := (&server{cfg: config.Admin{}}).routes(http.FileServer(http.FS(static)))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("PWA index: got %d, want 200", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("Content-Security-Policy header is missing")
	}
	if !imageSourcesRestricted(csp) {
		t.Fatalf("CSP does not restrict image sources: %q", csp)
	}
}

// TestSettingsModalMarkup は設定モーダルのタブ構成と、左下の単一入口への整理を確認する。
func TestSettingsModalMarkup(t *testing.T) {
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		t.Fatal(err)
	}
	mux := (&server{cfg: config.Admin{}}).routes(http.FileServer(http.FS(static)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("PWA index: got %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="appSettingsBtn"`,
		`id="appSettingsModal"`,
		`data-settings-tab="security"`,
		`data-settings-tab="bots"`,
		`data-settings-tab="devices"`,
		`data-settings-tab="notifications"`,
		`data-settings-tab="connection"`,
		`id="settingsPanel-security"`,
		`id="settingsPanel-bots"`,
		`id="settingsPanel-devices"`,
		`id="settingsPanel-notifications"`,
		`id="settingsPanel-connection"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("settings modal markup missing %s", want)
		}
	}
	for _, gone := range []string{
		`id="currentUsername"`,
		`id="securityBtn"`,
		`id="notifSettingsBtn"`,
		`id="securityModal"`,
		`id="notifSheet"`,
	} {
		if strings.Contains(body, gone) {
			t.Errorf("old sidebar/security markup still present: %s", gone)
		}
	}
}

// TestSettingsModalFixedSize は、設定モーダルの外形が固定で、タブの中身だけが
// スクロールすることを確認する。あわせて、接続情報タブの分かりにくい文言が
// 残っていないことも確認する。
func TestSettingsModalFixedSize(t *testing.T) {
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		t.Fatal(err)
	}
	mux := (&server{cfg: config.Admin{}}).routes(http.FileServer(http.FS(static)))

	get := func(path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got %d, want 200", path, rec.Code)
		}
		return rec.Body.String()
	}
	index := get("/")
	app := get("/app.js")

	if !strings.Contains(index, `class="modal modal-settings"`) {
		t.Error("settings modal does not use the fixed-size modal class")
	}
	for _, want := range []string{
		".modal-settings {",
		"height: min(680px, calc(100vh - 32px));",
		".modal-settings .tab-panel {",
		"overflow-y: auto;",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("fixed-size modal CSS missing %q", want)
		}
	}

	// 接続情報タブの分かりにくい文は HTML にも JS の辞書にも残さない。
	for _, gone := range []string{
		"各 Bot の ID は application ID と bot user ID に共通です。",
		"Each bot ID is used as both its application ID and bot user ID.",
	} {
		if strings.Contains(index, gone) || strings.Contains(app, gone) {
			t.Errorf("confusing copy still present: %s", gone)
		}
	}
	for _, want := range []string{
		"Bot ID は Bot 1 つにつき 1 つです。接続に使うのは Bot トークンとチャンネル ID です。",
		"Each bot has one bot ID. To connect, use the bot token and the channel ID.",
	} {
		if !strings.Contains(index, want) && !strings.Contains(app, want) {
			t.Errorf("plain copy missing: %s", want)
		}
	}
}

// TestMediaProxyRequiresValidSignature は、メディアプロキシが署名のない、
// または改竄された URL を取得しないことを検証する。
// 契約: GET /api/media?url=<encoded>&sig=<署名>
func TestMediaProxyRequiresValidSignature(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })

	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	s := &server{db: d, cfg: config.Admin{}}
	mux := s.routes(http.NotFoundHandler())
	cookie, _ := createTestSession(t, d)
	target := url.QueryEscape(upstream.URL + "/pixel.png")

	for _, tc := range []struct{ name, path string }{
		{"unsigned", "/api/media?url=" + target},
		{"tampered", "/api/media?url=" + target + "&sig=deadbeef"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := requestWithCookie(httptest.NewRequest(http.MethodGet, tc.path, nil), cookie)
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("got %d, want 403", rec.Code)
			}
		})
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("proxy contacted the target %d time(s) without a valid signature", n)
	}
}
