package notify

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"noticord/internal/db"
	"noticord/internal/fcm"
	"noticord/internal/push"
)

type sendPayload struct {
	Message struct {
		Token        string            `json:"token"`
		Notification map[string]string `json:"notification"`
		Data         map[string]string `json:"data"`
	} `json:"message"`
}

type sendCapture struct {
	mu       sync.Mutex
	payloads []sendPayload
}

func (c *sendCapture) add(raw []byte) {
	var p sendPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
}

func (c *sendCapture) all() []sendPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]sendPayload, len(c.payloads))
	copy(out, c.payloads)
	return out
}

func newNotifyTestDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func newNotifyTestFCM(t *testing.T, sendHandler func([]byte) int) (*fcm.Sender, *sendCapture) {
	t.Helper()
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Helper()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	}))
	t.Cleanup(tokenSrv.Close)
	cap := &sendCapture{}
	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		cap.add(raw)
		status := http.StatusOK
		if sendHandler != nil {
			status = sendHandler(raw)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"name":"projects/test-project/messages/1"}`))
		} else {
			_, _ = w.Write([]byte(`{"error":{"status":"INTERNAL"}}`))
		}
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
	return fcm.New(creds, fcm.Options{TokenURL: tokenSrv.URL, SendBase: sendSrv.URL, Client: http.DefaultClient}), cap
}

func registerNotifyFCMDevice(t *testing.T, d *sql.DB, deviceID, token string, dataOnly bool) {
	t.Helper()
	now := time.Now()
	if err := db.CreateDeviceToken(d, db.DeviceToken{
		ID: deviceID, TokenHash: "hash-" + deviceID, DeviceName: "Test",
		CreatedAt: now.Unix(), LastUsedAt: now.Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertFCMTokenWithCapability(d, deviceID, token, dataOnly, now); err != nil {
		t.Fatal(err)
	}
}

func TestFanoutFCMLegacyTokenKeepsNotificationPayload(t *testing.T) {
	d := newNotifyTestDB(t)
	registerNotifyFCMDevice(t, d, "device-1", "legacy-token", false)
	sender, cap := newNotifyTestFCM(t, nil)
	Sender{DB: d, FCM: sender}.Send(push.Notification{
		Title: "title", Body: "body", URL: "/?c=c1", Tag: "noticord-c1", ChannelID: "c1",
	})
	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("sends = %d, want 1", len(sends))
	}
	if sends[0].Message.Notification["title"] != "title" || sends[0].Message.Notification["body"] != "body" {
		t.Fatalf("legacy notification = %#v", sends[0].Message.Notification)
	}
	// 旧クライアントは取り消し経路を持たないため管理行は作らない。
	active, _ := db.ListActiveNotificationTokens(d, "c1")
	if len(active) != 0 {
		t.Fatalf("legacy token recorded active notification: %+v", active)
	}
}

func TestFanoutFCMLegacyTokenCarriesMessageData(t *testing.T) {
	d := newNotifyTestDB(t)
	registerNotifyFCMDevice(t, d, "device-1", "legacy-token", false)
	sender, cap := newNotifyTestFCM(t, nil)
	Sender{DB: d, FCM: sender}.Send(push.Notification{
		Title:     "#alerts · bot",
		Body:      "disk full",
		URL:       "/?c=c1&m=m42",
		Tag:       "noticord-c1",
		ChannelID: "c1",
		MessageID: "m42",
	})
	sends := cap.all()
	if len(sends) != 1 {
		t.Fatalf("sends = %d, want 1", len(sends))
	}
	got := sends[0].Message
	if got.Notification["title"] != "#alerts · bot" || got.Notification["body"] != "disk full" {
		t.Fatalf("legacy notification = %#v", got.Notification)
	}
	for key, want := range map[string]string{
		"title":      "#alerts · bot",
		"body":       "disk full",
		"url":        "/?c=c1&m=m42",
		"tag":        "noticord-c1",
		"channel_id": "c1",
		"message_id": "m42",
	} {
		if got.Data[key] != want {
			t.Errorf("legacy data[%s] = %q, want %q (%#v)", key, got.Data[key], want, got.Data)
		}
	}
}

func TestReadDuringInFlightFCMSendDismissesNotification(t *testing.T) {
	d := newNotifyTestDB(t)
	registerNotifyFCMDevice(t, d, "device-1", "fcm-token-1", true)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	sender, cap := newNotifyTestFCM(t, func(raw []byte) int {
		var p sendPayload
		_ = json.Unmarshal(raw, &p)
		if p.Message.Data["type"] == "message" {
			once.Do(func() { close(started) })
			<-release
		}
		return http.StatusOK
	})

	done := make(chan struct{})
	go func() {
		Sender{DB: d, FCM: sender}.Send(push.Notification{
			Title: "title", Body: "body", URL: "/?c=c1", Tag: "noticord-c1", ChannelID: "c1",
		})
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("message send did not start")
	}
	// 送信中に既読にする。この時点ではまだ管理行が無い。
	Sender{DB: d, FCM: sender}.DismissChannel(context.Background(), "c1")
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("message send did not finish")
	}

	active, err := db.ListActiveNotificationTokens(d, "c1")
	if err != nil || len(active) != 0 {
		t.Fatalf("active notification remained: %+v err=%v", active, err)
	}
	sends := cap.all()
	if len(sends) != 2 {
		t.Fatalf("sends = %d, want message + dismiss", len(sends))
	}
	if sends[0].Message.Data["type"] != "message" {
		t.Fatalf("first send = %#v", sends[0].Message.Data)
	}
	if sends[1].Message.Notification != nil || sends[1].Message.Data["type"] != "dismiss" ||
		sends[1].Message.Data["channel_id"] != "c1" {
		t.Fatalf("dismiss send = %#v", sends[1])
	}
}

func TestDismissFailureKeepsActiveNotificationForRetry(t *testing.T) {
	d := newNotifyTestDB(t)
	registerNotifyFCMDevice(t, d, "device-1", "fcm-token-1", true)
	ok := false
	sender, _ := newNotifyTestFCM(t, func(raw []byte) int {
		if ok {
			return http.StatusOK
		}
		return http.StatusInternalServerError
	})
	if err := db.UpsertActiveNotification(d, "device-1", "c1", time.Now()); err != nil {
		t.Fatal(err)
	}
	notifier := Sender{DB: d, FCM: sender}
	notifier.DismissChannel(context.Background(), "c1")
	active, err := db.ListActiveNotificationTokens(d, "c1")
	if err != nil || len(active) != 1 {
		t.Fatalf("active row should remain after failed dismiss: %+v err=%v", active, err)
	}
	ok = true
	notifier.DismissChannel(context.Background(), "c1")
	active, err = db.ListActiveNotificationTokens(d, "c1")
	if err != nil || len(active) != 0 {
		t.Fatalf("active row should clear after retry succeeds: %+v err=%v", active, err)
	}
}
