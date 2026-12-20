package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"noticord/internal/auth"
	"noticord/internal/config"
	"noticord/internal/db"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func createTestSessionAt(t *testing.T, d *sql.DB, method string, now time.Time, ttl time.Duration) (*http.Cookie, string) {
	t.Helper()
	tok := randToken()
	if err := db.CreateSession(d, hashToken(tok), method, now, ttl); err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: sessionCookie, Value: tok}, tok
}

func createTestSession(t *testing.T, d *sql.DB) (*http.Cookie, string) {
	t.Helper()
	return createTestSessionAt(t, d, "password", time.Now(), time.Hour)
}

func requestWithCookie(req *http.Request, cookies ...*http.Cookie) *http.Request {
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	return req
}

func recorderCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func decodeJSONMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return m
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

var (
	testHashOnce  sync.Once
	testHashValue string
	testHashErr   error
)

func testAdminHash(t *testing.T) string {
	t.Helper()
	testHashOnce.Do(func() {
		testHashValue, testHashErr = auth.HashPassword("correct horse battery staple")
	})
	if testHashErr != nil {
		t.Fatal(testHashErr)
	}
	return testHashValue
}

func testAdminConfig(t *testing.T) config.Admin {
	t.Helper()
	return config.Admin{
		Username:     "admin",
		PasswordHash: testAdminHash(t),
		Origin:       "https://noticord.example.test",
		RPID:         "noticord.example.test",
		Lang:         "en",
	}
}

func newAdminMux(t *testing.T, cfg config.Admin) (*server, http.Handler, *sql.DB) {
	t.Helper()
	d := newTestDB(t)
	s := &server{db: d, cfg: cfg}
	return s, s.routes(http.NotFoundHandler()), d
}

func doJSON(t *testing.T, mux http.Handler, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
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
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}
