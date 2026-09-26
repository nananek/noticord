package push

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"noticord/internal/db"
)

// subscriptionKeyMaterial は送信処理が暗号化まで到達できる有効な購読鍵を返す。
func subscriptionKeyMaterial(t *testing.T) (p256dh, auth string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(secret)
}

// TestSendRefusesLocalTarget は、購読先がローカル/内部宛先の場合に
// 送信処理がリクエストを発行せず失敗することを検証する。
func TestSendRefusesLocalTarget(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	p256dh, auth := subscriptionKeyMaterial(t)
	sender := New(db.VAPID{Public: pub, Private: priv, Subject: "admin@example.com"}, false)
	sub := db.Subscription{Endpoint: srv.URL + "/push", P256dh: p256dh, Auth: auth}

	done := make(chan error, 1)
	go func() {
		_, err := sender.Send(sub, Notification{Title: "test", Body: "test"})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("内部宛先の購読が受理された。送信は失敗しなければならない")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("内部宛先への送信が 3 秒以内に完了しなかった")
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("内部宛先へ %d 件のリクエストが到達した。送信してはならない", n)
	}
}
