package egress

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestAllowed(t *testing.T) {
	for _, tc := range []struct {
		ip   string
		want bool
	}{
		{"8.8.8.8", true},
		{"1.1.1.1", true},
		{"2606:4700:4700::1111", true},

		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"172.31.255.255", false},
		{"192.168.1.1", false},
		{"100.64.0.1", false},      // tailnet
		{"100.100.100.100", false}, // tailscale MagicDNS
		{"169.254.169.254", false}, // クラウドのメタデータ
		{"0.0.0.0", false},
		{"0.1.2.3", false},
		{"224.0.0.1", false},
		{"255.255.255.255", false},
		{"192.0.2.1", false},
		{"198.18.0.1", false},
		{"::", false},
		{"::1", false},
		{"fe80::1", false},
		{"fe80::1%eth0", false},
		{"fc00::1", false},
		{"fd12:3456::1", false},
		{"ff02::1", false},
		{"::ffff:127.0.0.1", false}, // IPv4 射影
		{"::ffff:10.0.0.1", false},
		{"::ffff:100.64.0.1", false},
		{"64:ff9b::7f00:1", false}, // NAT64 経由の loopback
		{"2002:7f00:1::", false},   // 6to4 経由の loopback
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", false},
		{"2001:db8::1", false},
	} {
		ip, err := netip.ParseAddr(tc.ip)
		if err != nil {
			t.Fatalf("%s: %v", tc.ip, err)
		}
		if got := Allowed(ip); got != tc.want {
			t.Errorf("Allowed(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
	if Allowed(netip.Addr{}) {
		t.Error("Allowed(zero Addr) = true")
	}
}

// 実物のガードのまま、loopback 宛の接続が張られないことを検証する。
func TestClientRefusesLocalDestinations(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())

	c := NewClient(3 * time.Second)
	for _, target := range []string{
		srv.URL,                    // IP リテラル
		"http://localhost:" + port, // 名前解決で loopback になるホスト名
		"http://[::ffff:127.0.0.1]:" + port,
	} {
		resp, err := c.Get(target)
		if err == nil {
			resp.Body.Close()
			t.Errorf("%s: request succeeded; it must be refused", target)
			continue
		}
		if !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: err = %v, want ErrBlocked", target, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("local server received %d request(s)", n)
	}
}

// allowLoopback は dialControl を差し替え、loopback の待ち受けへ届くようにする。
// 検査対象はガード以外(リダイレクト・タイムアウト)の設定であることを明示するため、
// クライアントは本番と同じ NewClient から作る。
func allowLoopback(t *testing.T) {
	t.Helper()
	prev := dialControl
	dialControl = func(string, string, syscall.RawConn) error { return nil }
	t.Cleanup(func() { dialControl = prev })
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	allowLoopback(t)

	var hits atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirector.Close()

	resp, err := NewClient(3 * time.Second).Get(redirector.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("redirect was followed")
	}
	if !errors.Is(err, ErrRedirect) {
		t.Fatalf("err = %v, want ErrRedirect", err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("redirect target received %d request(s)", n)
	}
}

func TestClientTimeoutBoundsStalledServer(t *testing.T) {
	allowLoopback(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		var held []net.Conn // 接続を開いたまま、応答しない
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			held = append(held, c)
		}
	}()

	start := time.Now()
	resp, err := NewClient(300 * time.Millisecond).Get("http://" + ln.Addr().String())
	if err == nil {
		resp.Body.Close()
		t.Fatal("request to a stalled server succeeded")
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("err = %v, want a timeout", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("stalled request took %v; the client timeout did not bound it", d)
	}
}
