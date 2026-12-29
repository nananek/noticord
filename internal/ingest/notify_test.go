package ingest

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

type ingestFCMPayload struct {
	Message struct {
		Token        string            `json:"token"`
		Notification map[string]string `json:"notification"`
		Data         map[string]string `json:"data"`
	} `json:"message"`
}

type ingestFCMCapture struct {
	mu      sync.Mutex
	payload []ingestFCMPayload
}

func (c *ingestFCMCapture) add(raw []byte) {
	var p ingestFCMPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	c.mu.Lock()
	c.payload = append(c.payload, p)
	c.mu.Unlock()
}

func (c *ingestFCMCapture) all() []ingestFCMPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ingestFCMPayload, len(c.payload))
	copy(out, c.payload)
	return out
}

// newIngestFCMSender は送信先だけをテストサーバーに差し替えた FCM Sender を返す。
func newIngestFCMSender(t *testing.T) (*fcm.Sender, *ingestFCMCapture) {
	t.Helper()
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	}))
	t.Cleanup(tokenSrv.Close)

	cap := &ingestFCMCapture{}
	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		cap.add(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/test-project/messages/1"}`))
	}))
	t.Cleanup(sendSrv.Close)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	creds := &fcm.Credentials{
		ProjectID:   "test-project",
		ClientEmail: "noticord@test-project.iam.gserviceaccount.com",
		PrivateKey:  key,
		TokenURI:    tokenSrv.URL,
	}
	sender := fcm.New(creds, fcm.Options{TokenURL: tokenSrv.URL, SendBase: sendSrv.URL, Client: http.DefaultClient})
	return sender, cap
}

// registerIngestFCMToken はデバイストークンと FCM トークンの登録を用意する。
func registerIngestFCMToken(t *testing.T, d *sql.DB, deviceID, token string) {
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

func TestWebhookFCMDeliveredWithoutVAPID(t *testing.T) {
	_, tok, d := setupWithDB(t)
	registerIngestFCMToken(t, d, "device-1", "fcm-token-1")
	// VAPID 未設定(Web Push 不可)でも FCM は送られる。
	if v, err := db.LoadVAPID(d); err != nil || v.Public != "" || v.Private != "" {
		t.Fatalf("expected no VAPID: %+v err=%v", v, err)
	}
	sender, cap := newIngestFCMSender(t)
	mux := http.NewServeMux()
	(&Handler{DB: d, FCM: sender}).Routes(mux)

	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/"+tok.ID+"/"+tok.Token, strings.NewReader(`{"content":"hello fcm"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("webhook: got %d body=%s", rec.Code, rec.Body.String())
	}

	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("fcm sends = %d, want 1", len(sends))
	}
	got := sends[0].Message
	if got.Token != "fcm-token-1" {
		t.Fatalf("token = %q", got.Token)
	}
	if got.Notification != nil {
		t.Fatalf("expected data-only fcm message, got notification = %#v", got.Notification)
	}
	if got.Data["title"] != "#alerts · grafana" || got.Data["body"] != "hello fcm" {
		t.Fatalf("data title/body = %#v", got.Data)
	}
	msgs, err := db.ListMessagesByChannel(d, tok.ChannelID, 10)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("messages = %#v err=%v", msgs, err)
	}
	wantMessageID := strconv.FormatInt(msgs[0].ID, 10)
	if got.Data["type"] != "message" ||
		got.Data["url"] != "/?c="+tok.ChannelID+"&m="+wantMessageID ||
		got.Data["tag"] != "noticord-"+tok.ChannelID ||
		got.Data["channel_id"] != tok.ChannelID ||
		got.Data["message_id"] != wantMessageID {
		t.Fatalf("data = %#v", got.Data)
	}
	active, err := db.ListActiveNotificationTokens(d, tok.ChannelID)
	if err != nil || len(active) != 1 || active[0].DeviceTokenID != "device-1" || active[0].Token != "fcm-token-1" {
		t.Fatalf("active notifications = %#v err=%v", active, err)
	}
}

func TestWebhookMutedChannelSkipsFCM(t *testing.T) {
	_, tok, d := setupWithDB(t)
	ch, err := db.GetChannel(d, tok.ChannelID)
	if err != nil || ch == nil {
		t.Fatalf("get channel: %v", err)
	}
	ch.Notify = false
	if err := db.UpdateChannel(d, *ch); err != nil {
		t.Fatal(err)
	}
	registerIngestFCMToken(t, d, "device-1", "fcm-token-1")
	sender, cap := newIngestFCMSender(t)
	mux := http.NewServeMux()
	(&Handler{DB: d, FCM: sender}).Routes(mux)

	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/"+tok.ID+"/"+tok.Token, strings.NewReader(`{"content":"quiet"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("webhook: got %d body=%s", rec.Code, rec.Body.String())
	}
	if sends := cap.all(); len(sends) != 0 {
		t.Fatalf("muted channel sent fcm: %#v", sends)
	}
}

func TestWebhookReadAfterPublishDismissesNotification(t *testing.T) {
	_, tok, d := setupWithDB(t)
	registerIngestFCMToken(t, d, "device-1", "fcm-token-1")
	sender, cap := newIngestFCMSender(t)
	h := &Handler{DB: d, FCM: sender}
	// SSE 配信直後(通知送信前)に画面が既読にした状況を再現する。
	h.OnEvent = func(kind string, m db.Message) {
		if kind == "message" {
			if _, err := db.BumpChannelReadGeneration(d, m.ChannelID, time.Now()); err != nil {
				t.Errorf("bump generation: %v", err)
			}
		}
	}
	mux := http.NewServeMux()
	h.Routes(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/"+tok.ID+"/"+tok.Token, strings.NewReader(`{"content":"read during send"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("webhook: got %d body=%s", rec.Code, rec.Body.String())
	}
	sends := cap.all()
	if len(sends) != 2 {
		t.Fatalf("fcm sends = %d, want message + dismiss: %#v", len(sends), sends)
	}
	if sends[0].Message.Data["type"] != "message" {
		t.Fatalf("first send data = %#v", sends[0].Message.Data)
	}
	if sends[1].Message.Notification != nil || sends[1].Message.Data["type"] != "dismiss" ||
		sends[1].Message.Data["channel_id"] != tok.ChannelID {
		t.Fatalf("dismiss send = %#v", sends[1])
	}
	active, err := db.ListActiveNotificationTokens(d, tok.ChannelID)
	if err != nil || len(active) != 0 {
		t.Fatalf("active notifications = %+v err=%v", active, err)
	}
}

func TestWebhookLiteralEmptyBodyIsNotOverwrittenByAttachment(t *testing.T) {
	_, tok, d := setupWithDB(t)
	registerIngestFCMToken(t, d, "device-1", "fcm-token-1")
	sender, cap := newIngestFCMSender(t)
	mux := http.NewServeMux()
	(&Handler{DB: d, FCM: sender}).Routes(mux)

	payload := map[string]any{
		"content":     "(空のメッセージ)",
		"attachments": []map[string]any{{"id": 0, "filename": "pixel.png"}},
	}
	req := multipartImageRequest(t, http.MethodPost,
		"http://example.test/api/webhooks/"+tok.ID+"/"+tok.Token,
		payload,
		[]struct {
			Index, Name, ContentType string
			Data                     []byte
		}{{"0", "pixel.png", "image/png", png}})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("webhook: got %d body=%s", rec.Code, rec.Body.String())
	}
	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("fcm sends = %d, want 1", len(sends))
	}
	if got := sends[0].Message.Data["body"]; got != "(空のメッセージ)" {
		t.Fatalf("body = %q, want literal message body", got)
	}
}
