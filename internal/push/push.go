// Package push は Web Push (VAPID) 送信の薄いラッパ。
package push

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"noticord/internal/db"
	"noticord/internal/egress"
)

// Timeout は 1 件の Web Push 送信(接続・TLS・応答受信の全体)に許す上限。
// 応答しない購読先が受信ハンドラや他の購読への送信を止め続けないための時間制限。
const Timeout = 10 * time.Second

const maxEndpointLen = 2048

// ErrEndpoint は購読 endpoint が送信先として許可されないことを表す。
var ErrEndpoint = errors.New("push endpoint is not allowed")

// client は Web Push 送信専用の共有クライアント(公開アドレス宛のみ・リダイレクト不追従)。
var client = egress.NewClient(Timeout)

// ValidateEndpoint は購読 endpoint が Web Push サービスの宛先として妥当かを検査する。
// 主要なプッシュサービス(FCM / Mozilla / Apple / WNS)はすべて 443 番の HTTPS で、
// ホスト名で公開されている。IP リテラルや平文 HTTP は受け付けない。
// 名前解決後の接続先アドレスは、送信時に egress のガードが別途検査する。
func ValidateEndpoint(endpoint string) error {
	if len(endpoint) > maxEndpointLen {
		return fmt.Errorf("%w: too long", ErrEndpoint)
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("%w: malformed URL", ErrEndpoint)
	}
	switch {
	case u.Scheme != "https":
		return fmt.Errorf("%w: https is required", ErrEndpoint)
	case u.User != nil:
		return fmt.Errorf("%w: credentials in URL", ErrEndpoint)
	case u.Hostname() == "":
		return fmt.Errorf("%w: missing host", ErrEndpoint)
	case u.Port() != "" && u.Port() != "443":
		return fmt.Errorf("%w: only port 443 is allowed", ErrEndpoint)
	}
	if _, err := netip.ParseAddr(u.Hostname()); err == nil {
		return fmt.Errorf("%w: IP address hosts are not allowed", ErrEndpoint)
	}
	return nil
}

// EndpointHost は購読 endpoint からホスト名だけを取り出す。
// 送信先が Apple(web.push.apple.com)か FCM(fcm.googleapis.com)かを
// 秘密のパス部分を晒さずにログ判別するために使う。
func EndpointHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return "?"
	}
	return u.Host
}

// Notification は Service Worker へ渡す JSON ペイロード。
type Notification struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	URL       string `json:"url,omitempty"`
	Tag       string `json:"tag,omitempty"`
	ChannelID string `json:"-"`
	MessageID string `json:"-"`

	// ReadGeneration は通知作成時に取得したチャンネルの既読世代。
	// SSE 配信より前に取得し、送信中の既読を検出するために使う。
	ReadGeneration    int64 `json:"-"`
	ReadGenerationSet bool  `json:"-"`
}

type Sender struct {
	v     db.VAPID
	debug bool
	// doer は送信に使うクライアント。nil なら共有の egress クライアントを使う(テスト用の差し替え点)。
	doer webpush.HTTPClient
}

func New(v db.VAPID, debug bool) Sender { return Sender{v: v, debug: debug} }

// Send は単一購読へ送信し、HTTP ステータスコードを返す。
// 404/410 は購読失効を意味するため、呼び出し側で購読削除に使う。
func (s Sender) Send(sub db.Subscription, n Notification) (int, error) {
	// 過去に保存された購読も含め、送信の都度 endpoint を検査する。
	if err := ValidateEndpoint(sub.Endpoint); err != nil {
		return 0, err
	}
	payload, err := json.Marshal(n)
	if err != nil {
		return 0, err
	}

	// 重要: webpush-go は JWT の sub クレームに自動で "mailto:" を前置する
	// (vapid.go: `"sub": fmt.Sprintf("mailto:%s", subscriber)`)。
	// したがって Subscriber には mailto: を含まない素のアドレスを渡す。
	// "mailto:foo@bar" をそのまま渡すと sub が "mailto:mailto:foo@bar" となり、
	// 厳格な Apple Push は 403 を返す(Mozilla は緩いため通ってしまう)。
	subscriber := strings.TrimPrefix(strings.TrimSpace(s.v.Subject), "mailto:")

	opts := &webpush.Options{
		Subscriber:      subscriber,
		VAPIDPublicKey:  s.v.Public,
		VAPIDPrivateKey: s.v.Private,
		TTL:             86400,
		Urgency:         webpush.UrgencyHigh,
	}
	// 送信は必ず時間制限・接続先制限つきのクライアントで行う。
	var hc webpush.HTTPClient = client
	if s.doer != nil {
		hc = s.doer
	}
	// デバッグ時は 4xx/5xx のプッシュサービス応答ボディ(Apple は具体的な
	// 拒否理由を返す)を傍受してログする。
	if s.debug {
		hc = &loggingClient{inner: hc}
	}
	opts.HTTPClient = hc

	resp, err := webpush.SendNotification(payload, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.P256dh,
			Auth:   sub.Auth,
		},
	}, opts)
	if err != nil {
		// 接続先の拒否は理由だけを返し、名前解決で得た内部アドレスを呼び出し側へ漏らさない。
		if errors.Is(err, egress.ErrBlocked) {
			return 0, egress.ErrBlocked
		}
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

// Result は 1 件の購読への送信結果。
type Result struct {
	Sub    db.Subscription
	Status int
	Err    error
}

// SendAll は全購読へ並列に送信し、subs と同じ順序で結果を返す。
// 各送信は Timeout で打ち切られるため、応答しない購読が 1 件あっても
// 全体の所要時間は最大でも Timeout 程度に収まる。
func (s Sender) SendAll(subs []db.Subscription, n Notification) []Result {
	results := make([]Result, len(subs))
	var wg sync.WaitGroup
	for i, sub := range subs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, err := s.Send(sub, n)
			results[i] = Result{Sub: sub, Status: status, Err: err}
		}()
	}
	wg.Wait()
	return results
}

// loggingClient は 4xx/5xx 時のプッシュサービス応答(host・status・本文)を
// ログする。秘密情報(JWT / Authorization / 購読鍵)は意図的にログしない。
type loggingClient struct {
	inner webpush.HTTPClient
}

func (c *loggingClient) Do(req *http.Request) (*http.Response, error) {
	resp, err := c.inner.Do(req)
	if err != nil {
		return resp, err
	}
	if resp.StatusCode >= 400 {
		// ボディを読み切ってログし、呼び出し側が再度読めるよう詰め直す。
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		// プッシュサービス応答は外部入力。strconv.Quote でクォート・エスケープして
		// 改行注入を防ぐ(ログインジェクション対策。CodeQL のサニタイザに合致)。
		log.Printf("[debug] push response host=%s status=%d body=%s",
			req.URL.Host, resp.StatusCode, strconv.Quote(strings.TrimSpace(string(body))))
		resp.Body = io.NopCloser(bytes.NewReader(body))
	}
	return resp, err
}
