package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"noticord/internal/config"
	"noticord/internal/db"
)

func TestFCMRegisterRequiresDeviceToken(t *testing.T) {
	d := newTestDB(t)
	cfg := config.Admin{Username: "admin", PasswordHash: testAdminHash(t)}
	s := &server{db: d, cfg: cfg}
	mux := s.routes(http.NotFoundHandler())

	// 認証なしは 401。
	rec := doBearerJSON(t, mux, http.MethodPost, "/api/push/fcm/register", "", map[string]any{"token": "abc"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no auth: status = %d", rec.Code)
	}

	// セッション認証では登録できない(403)。
	cookie, _ := createTestSession(t, d)
	req := httptest.NewRequest(http.MethodPost, "/api/push/fcm/register", strings.NewReader(`{"token":"abc"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("session auth: status = %d", rec2.Code)
	}
}

func TestFCMRegisterAndUnregister(t *testing.T) {
	d := newTestDB(t)
	cfg := config.Admin{Username: "admin", PasswordHash: testAdminHash(t)}
	s := &server{db: d, cfg: cfg}
	mux := s.routes(http.NotFoundHandler())

	// アプリ認証コードを発行してデバイストークンへ交換する。
	code := randToken()
	if err := db.CreateAppAuthCode(d, hashToken(code), time.Now(), 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	token, deviceID := exchangeAppAuthCode(t, mux, code, "Pixel")

	if rec := doBearerJSON(t, mux, http.MethodPost, "/api/push/fcm/register", token, map[string]any{"token": "fcm-token-1", "data_only": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("register: status = %d body=%s", rec.Code, rec.Body.String())
	}
	regs, err := db.ListFCMTokens(d)
	if err != nil || len(regs) != 1 || regs[0].DeviceTokenID != deviceID || regs[0].Token != "fcm-token-1" || !regs[0].DataOnly {
		t.Fatalf("registered: %+v err=%v", regs, err)
	}

	// 不正なトークンは弾く。
	if rec := doBearerJSON(t, mux, http.MethodPost, "/api/push/fcm/register", token, map[string]any{"token": "has space"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid token: status = %d", rec.Code)
	}
	if rec := doBearerJSON(t, mux, http.MethodPost, "/api/push/fcm/register", token, map[string]any{"token": strings.Repeat("x", fcmTokenMaxLen+1)}); rec.Code != http.StatusBadRequest {
		t.Fatalf("too long token: status = %d", rec.Code)
	}

	// 別の端末のトークン値を指定しても消えない。
	code2 := randToken()
	if err := db.CreateAppAuthCode(d, hashToken(code2), time.Now(), 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	token2, _ := exchangeAppAuthCode(t, mux, code2, "Other")
	if rec := doBearerJSON(t, mux, http.MethodDelete, "/api/push/fcm/register", token2, map[string]any{"token": "fcm-token-1"}); rec.Code != http.StatusNoContent {
		t.Fatalf("foreign unregister: status = %d", rec.Code)
	}
	regs, _ = db.ListFCMTokens(d)
	if len(regs) != 1 {
		t.Fatalf("foreign unregister removed a token: %+v", regs)
	}

	// 自分の登録は消せる。
	if rec := doBearerJSON(t, mux, http.MethodDelete, "/api/push/fcm/register", token, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("unregister: status = %d", rec.Code)
	}
	regs, _ = db.ListFCMTokens(d)
	if len(regs) != 0 {
		t.Fatalf("after unregister: %+v", regs)
	}
}
