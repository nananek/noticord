package push

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"noticord/internal/db"
	"noticord/internal/egress"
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

func TestValidateEndpoint(t *testing.T) {
	for _, tc := range []struct {
		endpoint string
		ok       bool
	}{
		{"https://fcm.googleapis.com/fcm/send/abc", true},
		{"https://updates.push.services.mozilla.com/wpush/v2/abc", true},
		{"https://web.push.apple.com/abc", true},
		{"https://wns2-par02p.notify.windows.com:443/w/?token=abc", true},

		{"", false},
		{"http://push.example.com/hook", false},
		{"https://127.0.0.1/hook", false},
		{"https://[::1]/hook", false},
		{"https://[::ffff:10.0.0.1]/hook", false},
		{"https://10.0.0.1/hook", false},
		{"https://100.64.0.1/hook", false},
		{"https://push.example.com:8443/hook", false},
		{"https://user:pass@push.example.com/hook", false},
		{"https:///hook", false},
		{"file:///etc/passwd", false},
		{"gopher://push.example.com/", false},
		{"//push.example.com/hook", false},
		{"https://push.example.com/" + strings.Repeat("a", maxEndpointLen), false},
	} {
		err := ValidateEndpoint(tc.endpoint)
		switch {
		case tc.ok && err != nil:
			t.Errorf("ValidateEndpoint(%.60q) = %v, want nil", tc.endpoint, err)
		case !tc.ok && !errors.Is(err, ErrEndpoint):
			t.Errorf("ValidateEndpoint(%.60q) = %v, want ErrEndpoint", tc.endpoint, err)
		}
	}
}

// 名前解決で loopback になるホスト名は、URL の検査を通っても接続段階で拒否される。
// (localhost の解決先は環境の hosts に依存するが、常に loopback である。)
func TestSendRefusesHostnameResolvingToLoopback(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	p256dh, auth := subscriptionKeyMaterial(t)
	sender := New(db.VAPID{Public: pub, Private: priv, Subject: "admin@example.com"}, true)
	_, err = sender.Send(db.Subscription{Endpoint: "https://localhost/push", P256dh: p256dh, Auth: auth}, Notification{Title: "t"})
	if !errors.Is(err, egress.ErrBlocked) {
		t.Fatalf("err = %v, want egress.ErrBlocked", err)
	}
	if err != egress.ErrBlocked {
		t.Fatalf("err = %q leaks the resolved address; want the bare sentinel", err)
	}
}

// barrierClient は全リクエストが同時に到達するまで応答を返さない。
// 逐次送信の実装では最初の 1 件が待たされ続けるため、必ずタイムアウトで失敗する。
type barrierClient struct {
	want    int64
	arrived atomic.Int64
	all     chan struct{}
}

func (c *barrierClient) Do(req *http.Request) (*http.Response, error) {
	if c.arrived.Add(1) == c.want {
		close(c.all)
	}
	select {
	case <-c.all:
		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(""))}, nil
	case <-time.After(3 * time.Second):
		return nil, errors.New("requests were not issued concurrently")
	}
}

func TestSendAllIsConcurrentAndOrdered(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	const n = 5
	subs := make([]db.Subscription, n)
	for i := range subs {
		p256dh, auth := subscriptionKeyMaterial(t)
		subs[i] = db.Subscription{ID: int64(i + 1), Endpoint: "https://push.example.com/" + strconv.Itoa(i), P256dh: p256dh, Auth: auth}
	}
	sender := New(db.VAPID{Public: pub, Private: priv, Subject: "admin@example.com"}, false)
	sender.doer = &barrierClient{want: n, all: make(chan struct{})}

	results := sender.SendAll(subs, Notification{Title: "t"})
	if len(results) != n {
		t.Fatalf("got %d results, want %d", len(results), n)
	}
	for i, r := range results {
		if r.Err != nil {
			t.Errorf("result %d: %v", i, r.Err)
		}
		if r.Status != http.StatusCreated {
			t.Errorf("result %d: status %d, want 201", i, r.Status)
		}
		if r.Sub.ID != subs[i].ID {
			t.Errorf("result %d belongs to subscription %d, want %d", i, r.Sub.ID, subs[i].ID)
		}
	}
}
