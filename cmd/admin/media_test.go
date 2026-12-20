package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"noticord/internal/config"
	"noticord/internal/db"
)

func newMediaServer(t *testing.T) (*server, http.Handler) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s := &server{db: d, cfg: config.Admin{}}
	cookie, _ := createTestSession(t, d)
	base := s.routes(http.NotFoundHandler())
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, requestWithCookie(r, cookie))
	})
	return s, mux
}

// allowLocalUpstream は取得クライアントをガード無しのものに差し替える。
// テスト用の上流は loopback にしか立てられないため、プロキシ本体の挙動の検証にのみ使う。
func allowLocalUpstream(t *testing.T) {
	t.Helper()
	prev := mediaClient
	mediaClient = &http.Client{}
	t.Cleanup(func() { mediaClient = prev })
}

var pngBytes = []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))

func getMediaPath(mux http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestMediaProxyServesSignedImage(t *testing.T) {
	allowLocalUpstream(t)
	s, mux := newMediaServer(t)

	var gotAccept, gotCookie, gotReferer string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept, gotCookie, gotReferer = r.Header.Get("Accept"), r.Header.Get("Cookie"), r.Header.Get("Referer")
		w.Header().Set("Content-Type", "text/html") // 上流の宣言は信用しない
		w.Write(pngBytes)
	}))
	defer upstream.Close()

	signed := s.signedMediaURL(upstream.URL + "/a.png")
	if signed == "" {
		t.Fatal("signedMediaURL returned nothing")
	}
	rec := getMediaPath(mux, signed)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), pngBytes) {
		t.Error("body was altered")
	}
	for k, want := range map[string]string{
		"Content-Type":            "image/png",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if gotCookie != "" || gotReferer != "" {
		t.Errorf("upstream saw Cookie=%q Referer=%q; nothing from the admin session may be forwarded", gotCookie, gotReferer)
	}
	if !strings.Contains(gotAccept, "image/") {
		t.Errorf("Accept = %q", gotAccept)
	}
}

func TestMediaProxyRejectsSignatureForAnotherURL(t *testing.T) {
	allowLocalUpstream(t)
	s, mux := newMediaServer(t)

	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(pngBytes)
	}))
	defer upstream.Close()

	signed, err := url.Parse(s.signedMediaURL(upstream.URL + "/allowed.png"))
	if err != nil {
		t.Fatal(err)
	}
	q := signed.Query()
	q.Set("url", upstream.URL+"/other.png") // 署名済みの sig を別 URL に流用
	rec := getMediaPath(mux, mediaPath+"?"+q.Encode())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
	if hits.Load() != 0 {
		t.Fatal("upstream was contacted")
	}
}

func TestMediaProxyOnlyServesRasterImages(t *testing.T) {
	allowLocalUpstream(t)
	s, mux := newMediaServer(t)

	for name, body := range map[string]string{
		"svg":  `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"html": `<html><script>alert(1)</script></html>`,
		"text": "hello",
	} {
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png") // 偽装
				w.Write([]byte(body))
			}))
			defer upstream.Close()
			rec := getMediaPath(mux, s.signedMediaURL(upstream.URL))
			if rec.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("got %d, want 415", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "alert") {
				t.Fatal("upstream content was relayed")
			}
		})
	}
}

func TestMediaProxyBoundsUpstreamBehavior(t *testing.T) {
	allowLocalUpstream(t)
	s, mux := newMediaServer(t)

	for name, handler := range map[string]http.HandlerFunc{
		"too large": func(w http.ResponseWriter, r *http.Request) {
			w.Write(pngBytes)
			w.Write(make([]byte, mediaMaxBytes)) // 上限を 1 バイト以上超える
		},
		"not found": func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		},
	} {
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(handler)
			defer upstream.Close()
			rec := getMediaPath(mux, s.signedMediaURL(upstream.URL))
			if rec.Code != http.StatusBadGateway {
				t.Fatalf("got %d, want 502", rec.Code)
			}
		})
	}
}

// 実物の取得クライアントのまま、署名済みであっても内部宛先へは接続しない。
func TestMediaProxyNeverReachesLocalDestinations(t *testing.T) {
	s, mux := newMediaServer(t)

	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(pngBytes)
	}))
	defer upstream.Close()

	rec := getMediaPath(mux, s.signedMediaURL(upstream.URL+"/pixel.png"))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("got %d, want 502", rec.Code)
	}
	if hits.Load() != 0 {
		t.Fatal("proxy reached a loopback destination")
	}
}

func TestSignedMediaURLRefusesUnproxyableURLs(t *testing.T) {
	s, _ := newMediaServer(t)
	for _, raw := range []string{
		"", "   ", "javascript:alert(1)", "data:image/png;base64,AAAA", "file:///etc/passwd",
		"ftp://example.com/a.png", "//example.com/a.png", "attachment://a.png",
		"https://user:pw@example.com/a.png", "https:///a.png",
		"https://example.com/" + strings.Repeat("a", mediaMaxURLLen),
	} {
		if got := s.signedMediaURL(raw); got != "" {
			t.Errorf("signedMediaURL(%.50q) = %q, want empty", raw, got)
		}
	}
	if got := s.signedMediaURL(" https://example.com/a.png "); !strings.HasPrefix(got, mediaPath+"?url=") {
		t.Errorf("valid URL was not signed: %q", got)
	}
}

// 履歴・SSE に載せる画像 URL は、元の外部 URL が 1 つも残らず、署名付きプロキシ URL か
// 添付参照のどちらかになる。画像以外のフィールドは変更されない。
func TestMessageViewProxiesEveryImageURL(t *testing.T) {
	s, _ := newMediaServer(t)

	const evil = "http://10.0.0.5:8888/beacon.gif"
	embeds := `[{
		"title":"t","description":"d","color":5814783,"url":"https://example.com/page",
		"author":{"name":"a","url":"https://example.com/author","icon_url":"` + evil + `?author"},
		"thumbnail":{"url":"` + evil + `?thumb"},
		"image":{"url":"https://example.com/graph.png"},
		"footer":{"text":"f","icon_url":"javascript:alert(1)"}
	},{
		"image":{"url":"attachment://graph.png"}
	},null]`
	view := s.messageView(db.Message{ID: 1, Avatar: evil + "?avatar", Embeds: embeds})

	if !strings.HasPrefix(view.Avatar, mediaPath+"?url=") || !strings.Contains(view.Avatar, "&sig=") {
		t.Fatalf("avatar = %q", view.Avatar)
	}

	dec := json.NewDecoder(strings.NewReader(view.Embeds))
	dec.UseNumber()
	var raw []map[string]any
	if err := dec.Decode(&raw); err != nil {
		t.Fatalf("embeds is not valid JSON: %v\n%s", err, view.Embeds)
	}
	if len(raw) != 3 {
		t.Fatalf("embed count = %d, want 3", len(raw))
	}
	first := raw[0]
	if first["title"] != "t" || first["description"] != "d" || first["url"] != "https://example.com/page" {
		t.Errorf("non-image fields changed: %v", first)
	}
	if n, ok := first["color"].(json.Number); !ok || n.String() != "5814783" {
		t.Errorf("color = %v, want 5814783", first["color"])
	}
	if a := first["author"].(map[string]any); a["url"] != "https://example.com/author" || a["name"] != "a" {
		t.Errorf("author link fields changed: %v", a)
	}
	for _, path := range [][2]string{{"author", "icon_url"}, {"thumbnail", "url"}, {"image", "url"}} {
		v, _ := first[path[0]].(map[string]any)[path[1]].(string)
		if !strings.HasPrefix(v, mediaPath+"?url=") || !strings.Contains(v, "&sig=") {
			t.Errorf("%s.%s = %q, want a signed proxy URL", path[0], path[1], v)
		}
	}
	if _, present := first["footer"].(map[string]any)["icon_url"]; present {
		t.Error("javascript: icon_url was kept")
	}
	if v := raw[1]["image"].(map[string]any)["url"]; v != "attachment://graph.png" {
		t.Errorf("attachment reference = %v, want it untouched", v)
	}
	// 元の URL は署名付きプロキシ URL の中で %エンコードされるので、素の形では現れない。
	if strings.Contains(view.Embeds, "://10.0.0.5") || strings.Contains(view.Avatar, "://10.0.0.5") {
		t.Error("an external URL survived outside a signed proxy URL")
	}
}

func TestMessageViewDropsImagesWithoutUsableInput(t *testing.T) {
	s, _ := newMediaServer(t)
	for _, tc := range []struct{ name, embeds string }{
		{"empty", ""},
		{"empty array", "[]"},
	} {
		if got := s.messageView(db.Message{Embeds: tc.embeds}).Embeds; got != tc.embeds {
			t.Errorf("%s: Embeds = %q, want unchanged", tc.name, got)
		}
	}
	if got := s.messageView(db.Message{Embeds: "not json"}).Embeds; got != "[]" {
		t.Errorf("invalid JSON: Embeds = %q, want []", got)
	}
	if got := s.messageView(db.Message{Avatar: "javascript:alert(1)"}).Avatar; got != "" {
		t.Errorf("avatar = %q, want empty", got)
	}
}
