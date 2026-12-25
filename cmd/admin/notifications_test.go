package main

import (
	"net/http"
	"testing"
	"time"

	"noticord/internal/db"
)

func TestMarkChannelReadDismissesActiveFCMNotifications(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	sender, cap := newTestFCMSender(t)
	s := &server{db: d, cfg: cfg, fcm: sender}
	mux := s.routes(http.NotFoundHandler())

	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	registerFCMToken(t, d, "device-1", "fcm-token-1")
	if err := db.UpsertActiveNotification(d, "device-1", ch.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	// 他チャンネルの通知管理は残る。
	other, err := db.CreateChannel(d, "other", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertActiveNotification(d, "device-1", other.ID, time.Now()); err != nil {
		t.Fatal(err)
	}

	// 未認証は 401。
	unauth := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/read", nil)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated read: status = %d", unauth.Code)
	}
	// 存在しないチャンネルは 404。
	cookie, _ := createTestSession(t, d)
	missing := doJSON(t, mux, http.MethodPost, "/api/channels/missing/read", nil, cookie)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing channel: status = %d", missing.Code)
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/read", nil, cookie)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("mark read: status = %d body=%s", rec.Code, rec.Body.String())
	}

	active, err := db.ListActiveNotificationTokens(d, ch.ID)
	if err != nil || len(active) != 0 {
		t.Fatalf("active notifications after read = %+v err=%v", active, err)
	}
	remaining, err := db.ListActiveNotificationTokens(d, other.ID)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("other channel active notifications = %+v err=%v", remaining, err)
	}

	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("fcm sends = %d, want 1", len(sends))
	}
	msg := sends[0].Message
	if msg.Token != "fcm-token-1" {
		t.Fatalf("token = %q", msg.Token)
	}
	if msg.Notification != nil {
		t.Fatalf("dismiss must be data-only, got notification = %#v", msg.Notification)
	}
	if msg.Data["type"] != "dismiss" || msg.Data["channel_id"] != ch.ID || msg.Data["url"] != "/?c="+ch.ID {
		t.Fatalf("data = %#v", msg.Data)
	}
	// 既読後にもう一度読んでも送信対象は無い。
	rec2 := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/read", nil, cookie)
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("second mark read: status = %d", rec2.Code)
	}
	if sends := cap.all(); len(sends) != 1 {
		t.Fatalf("second read sent fcm again: %#v", sends)
	}
}

func TestTestPushFCMSendsDataOnlyToCapableDevice(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	sender, cap := newTestFCMSender(t)
	s := &server{db: d, cfg: cfg, fcm: sender}
	mux := s.routes(http.NotFoundHandler())
	if _, err := db.EnsureVAPID(d, "mailto:test@example.com"); err != nil {
		t.Fatal(err)
	}
	registerFCMToken(t, d, "device-1", "fcm-token-1")
	cookie, _ := createTestSession(t, d)

	rec := doJSON(t, mux, http.MethodPost, "/api/test", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("test push: status = %d body=%s", rec.Code, rec.Body.String())
	}
	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("fcm sends = %d, want 1", len(sends))
	}
	msg := sends[0].Message
	if msg.Notification != nil {
		t.Fatalf("test push must be data-only, got notification = %#v", msg.Notification)
	}
	if msg.Data["type"] != "message" || msg.Data["channel_id"] != "noticord-test" ||
		msg.Data["title"] != "noticord" || msg.Data["body"] != "テスト通知です 🔔" {
		t.Fatalf("data = %#v", msg.Data)
	}
}
