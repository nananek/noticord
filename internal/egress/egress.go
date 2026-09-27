// Package egress は、外部入力に由来する宛先(Web Push の endpoint、メッセージ内の
// 画像 URL)へ admin プロセスが HTTP リクエストを送るときの共通ガードを提供する。
//
// 宛先の検査は URL 文字列ではなく、接続の直前に解決済みの IP アドレスに対して行う。
// ホスト名の見た目・DNS の再解決(DNS rebinding)・IPv4 射影アドレスなどに左右されず、
// 公開インターネット上のアドレス以外には TCP 接続自体を張らせない。
package egress

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

var (
	// ErrBlocked は接続先が公開インターネット上のアドレスではないことを表す。
	ErrBlocked = errors.New("destination address is not allowed")
	// ErrRedirect はリダイレクト応答を追従しないことを表す。
	ErrRedirect = errors.New("redirects are not followed")
)

// blocked は IsGlobalUnicast / IsPrivate では弾けない、公開経路に載らない範囲。
// tailnet(100.64.0.0/10)や、IPv4 を内包して private へ到達し得る変換用 IPv6 帯を含む。
var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // "this network"
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT / Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64(v4 を内包)
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use
	netip.MustParsePrefix("100::/64"),        // discard-only
	netip.MustParsePrefix("2001::/32"),       // Teredo(v4 を内包)
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
	netip.MustParsePrefix("2002::/16"),       // 6to4(v4 を内包)
}

// Allowed は ip が公開インターネット上の宛先として許可されるかを返す。
// loopback・private・link-local(クラウドのメタデータ含む)・multicast・
// 未指定アドレス・CGNAT(tailnet)などはすべて拒否する。
func Allowed(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range blocked {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// control は net.Dialer.Control として、名前解決後・connect 直前のアドレスを検査する。
// 再接続やリダイレクト先、複数 A レコードのフォールバックでも毎回呼ばれる。
func control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !Allowed(ap.Addr()) {
		return ErrBlocked
	}
	return nil
}

// dialControl はテストが loopback の待ち受けへ届くよう差し替えるための間接参照。
// 本番コードからは変更しない。
var dialControl = control

// NewClient は公開インターネット宛専用の HTTP クライアントを返す。
//   - 接続先は Allowed なアドレスに限る。
//   - リダイレクトは追従しない(追従先は別の宛先になり得るため)。
//   - プロキシ環境変数は無視する。プロキシ経由だと検査対象が宛先ではなくプロキシになる。
//   - 接続・TLS・応答受信を含む全体を timeout で打ち切る。
func NewClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: dialControl}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: 5 * time.Second,
			IdleConnTimeout:     30 * time.Second,
			MaxIdleConns:        16,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRedirect },
	}
}
