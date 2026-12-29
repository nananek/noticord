package main

import (
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"noticord/internal/db"
	"noticord/internal/fcm"
)

var (
	testFCMKeyOnce sync.Once
	testFCMKey     *rsa.PrivateKey
	testFCMKeyErr  error
)

func testFCMPrivateKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	testFCMKeyOnce.Do(func() {
		testFCMKey, testFCMKeyErr = rsa.GenerateKey(rand.Reader, 2048)
	})
	if testFCMKeyErr != nil {
		t.Fatal(testFCMKeyErr)
	}
	return testFCMKey
}

type fcmSendPayload struct {
	Message struct {
		Token        string            `json:"token"`
		Notification map[string]string `json:"notification"`
		Data         map[string]string `json:"data"`
	} `json:"message"`
}

type fcmCapture struct {
	mu      sync.Mutex
	payload []fcmSendPayload
}

func (c *fcmCapture) add(raw []byte) {
	var p fcmSendPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	c.mu.Lock()
	c.payload = append(c.payload, p)
	c.mu.Unlock()
}

func (c *fcmCapture) all() []fcmSendPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]fcmSendPayload, len(c.payload))
	copy(out, c.payload)
	return out
}

// newTestFCMSender は FCM の送信先だけをローカルのテストサーバーに差し替えた Sender を作る。
func newTestFCMSender(t *testing.T) (*fcm.Sender, *fcmCapture) {
	t.Helper()
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	}))
	t.Cleanup(tokenSrv.Close)

	cap := &fcmCapture{}
	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		cap.add(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/test-project/messages/1"}`))
	}))
	t.Cleanup(sendSrv.Close)

	creds := &fcm.Credentials{
		ProjectID:   "test-project",
		ClientEmail: "noticord@test-project.iam.gserviceaccount.com",
		PrivateKey:  testFCMPrivateKey(t),
		TokenURI:    tokenSrv.URL,
	}
	sender := fcm.New(creds, fcm.Options{TokenURL: tokenSrv.URL, SendBase: sendSrv.URL, Client: http.DefaultClient})
	return sender, cap
}

// registerFCMToken はデバイストークンと FCM トークンの登録を用意する。
func registerFCMToken(t *testing.T, d *sql.DB, deviceID, token string) {
	t.Helper()
	now := time.Now()
	if err := db.CreateDeviceToken(d, db.DeviceToken{
		ID: deviceID, TokenHash: "hash-" + deviceID, DeviceName: "Test Device",
		CreatedAt: now.Unix(), LastUsedAt: now.Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertFCMTokenWithCapability(d, deviceID, token, true, now); err != nil {
		t.Fatal(err)
	}
}

func TestBotMessageCreateSendsFCM(t *testing.T) {
	s, _, _, d, _, token := newBotTestEnv(t)
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	registerFCMToken(t, d, "device-1", "fcm-token-1")
	// VAPID 未設定でも FCM は届く。
	if v, err := db.LoadVAPID(d); err != nil || v.Public != "" || v.Private != "" {
		t.Fatalf("expected no VAPID in fresh DB: %+v err=%v", v, err)
	}
	sender, cap := newTestFCMSender(t)
	s.fcm = sender

	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "needs approval",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST message: %d %s", resp.StatusCode, body)
	}
	var posted map[string]any
	if err := json.Unmarshal(body, &posted); err != nil {
		t.Fatal(err)
	}
	mid, _ := posted["id"].(string)
	stored, err := db.GetMessageBySnowflake(d, mid)
	if err != nil || stored == nil {
		t.Fatalf("stored message: %v", err)
	}
	internalID := strconv.FormatInt(stored.ID, 10)

	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("fcm sends = %d, want 1", len(sends))
	}
	got := sends[0].Message
	if got.Token != "fcm-token-1" {
		t.Fatalf("token = %q", got.Token)
	}
	// Webhook 受信と同じ data-only のタイトル・本文・URL・タグになる。
	if got.Notification != nil {
		t.Fatalf("expected data-only fcm message, got notification = %#v", got.Notification)
	}
	if got.Data["title"] != "#alerts · noticord" || got.Data["body"] != "needs approval" {
		t.Fatalf("data = %#v", got.Data)
	}
	if got.Data["type"] != "message" ||
		got.Data["url"] != "/?c="+ch.ID+"&m="+internalID ||
		got.Data["tag"] != "noticord-"+ch.ID ||
		got.Data["channel_id"] != ch.ID ||
		got.Data["message_id"] != internalID {
		t.Fatalf("data = %#v (message id %s)", got.Data, internalID)
	}

	// embed だけの投稿も Webhook と同じく embed 要約を本文にする。
	resp, body = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"embeds": []map[string]any{{"title": "Request", "description": "please approve"}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST embed: %d %s", resp.StatusCode, body)
	}
	sends = cap.all()
	if len(sends) != 2 {
		t.Fatalf("fcm sends = %d, want 2", len(sends))
	}
	if body := sends[1].Message.Data["body"]; body != "Request\nplease approve" {
		t.Fatalf("embed body = %q", body)
	}

	// 編集・削除では通知しない(Webhook 経路と同じ)。
	resp, body = botReq(t, http.MethodPatch, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, map[string]any{"content": "approved"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH message: %d %s", resp.StatusCode, body)
	}
	resp, body = botReq(t, http.MethodDelete, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE message: %d %s", resp.StatusCode, body)
	}
	if sends := cap.all(); len(sends) != 2 {
		t.Fatalf("edit/delete sent notifications: fcm sends = %d, want 2", len(sends))
	}
}

func TestBotMessageCreateMutedChannelSendsNothing(t *testing.T) {
	s, _, _, d, _, token := newBotTestEnv(t)
	ch, err := db.CreateChannel(d, "muted", "")
	if err != nil {
		t.Fatal(err)
	}
	ch.Notify = false
	if err := db.UpdateChannel(d, ch); err != nil {
		t.Fatal(err)
	}
	registerFCMToken(t, d, "device-1", "fcm-token-1")
	sender, cap := newTestFCMSender(t)
	s.fcm = sender

	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "quiet please",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST message: %d %s", resp.StatusCode, body)
	}
	if sends := cap.all(); len(sends) != 0 {
		t.Fatalf("muted channel sent fcm: %#v", sends)
	}
}

// TestBotMessageFCMWithoutVAPID は VAPID 未設定(Web Push 不可)でも
// Bot 投稿の FCM が送られることを明示的に確認する。
func TestBotMessageFCMWithoutVAPID(t *testing.T) {
	s, _, _, d, _, token := newBotTestEnv(t)
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	registerFCMToken(t, d, "device-1", "fcm-token-1")
	v, err := db.LoadVAPID(d)
	if err != nil || v.Public != "" || v.Private != "" {
		t.Fatalf("expected no VAPID: %+v err=%v", v, err)
	}
	sender, cap := newTestFCMSender(t)
	s.fcm = sender

	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "still notified",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST message: %d %s", resp.StatusCode, body)
	}
	sends := cap.all()
	if len(sends) != 1 || sends[0].Message.Notification != nil || sends[0].Message.Data["body"] != "still notified" {
		t.Fatalf("fcm sends without VAPID = %#v", sends)
	}
	if !strings.HasPrefix(sends[0].Message.Data["url"], "/?c="+ch.ID+"&m=") ||
		sends[0].Message.Data["message_id"] == "" {
		t.Fatalf("fcm url/message_id = %#v", sends[0].Message.Data)
	}
}
