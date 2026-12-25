// Package fcm は Firebase Cloud Messaging (HTTP v1) への送信を行う。
// 運用者が設定で有効にした場合だけ使われ、無効時は一切の送信をしない。
// 資格情報はサービスアカウント JSON ファイルから読み、秘密は保存しない。
package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"noticord/internal/egress"
)

// Timeout は OAuth トークン取得と送信 1 件ごとの上限。
const Timeout = 15 * time.Second

const (
	defaultTokenURL  = "https://oauth2.googleapis.com/token"
	defaultSendBase  = "https://fcm.googleapis.com"
	messagingScope   = "https://www.googleapis.com/auth/firebase.messaging"
	maxResponseBytes = 64 << 10
)

// Credentials はサービスアカウント JSON から読み取った送信資格情報。
type Credentials struct {
	ProjectID   string
	ClientEmail string
	PrivateKey  *rsa.PrivateKey
	TokenURI    string
}

// serviceAccount はサービスアカウント JSON の形。秘密鍵そのものは保持しない
// (パース済みの鍵だけを持つ)。
type serviceAccount struct {
	Type        string `json:"type"`
	ProjectID   string `json:"project_id"`
	PrivateKey  string `json:"private_key"`
	ClientEmail string `json:"client_email"`
	TokenURI    string `json:"token_uri"`
}

// LoadCredentials はサービスアカウント JSON ファイルを読む。
func LoadCredentials(path string) (*Credentials, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read FCM credentials: %w", err)
	}
	var sa serviceAccount
	if err := json.Unmarshal(raw, &sa); err != nil {
		return nil, fmt.Errorf("parse FCM credentials: %w", err)
	}
	if sa.Type != "service_account" {
		return nil, errors.New("FCM credentials: not a service account key")
	}
	if sa.ProjectID == "" || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, errors.New("FCM credentials: project_id, client_email and private_key are required")
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, errors.New("FCM credentials: private_key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		// PKCS#8 で読めない場合は PKCS#1 としても試す。
		rsaKey, err1 := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err1 != nil {
			return nil, fmt.Errorf("FCM credentials: parse private_key: %w", err)
		}
		parsed = rsaKey
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("FCM credentials: private_key is not RSA")
	}
	tokenURI := sa.TokenURI
	if tokenURI == "" {
		tokenURI = defaultTokenURL
	}
	return &Credentials{
		ProjectID:   sa.ProjectID,
		ClientEmail: sa.ClientEmail,
		PrivateKey:  rsaKey,
		TokenURI:    tokenURI,
	}, nil
}

// Options は Sender の接続先と時刻の差し替え(主にテスト用)。
type Options struct {
	TokenURL  string
	SendBase  string
	Client    *http.Client
	Now       func() time.Time
	ProjectID string // 資格情報の project_id を上書きする
}

// Sender は FCM への送信者。アクセストークンは期限までキャッシュする。
type Sender struct {
	creds     *Credentials
	projectID string
	tokenURL  string
	sendBase  string
	client    *http.Client
	now       func() time.Time

	mu          sync.Mutex
	cachedToken string
	expiresAt   time.Time
}

// New は Sender を作る。
func New(creds *Credentials, opts Options) *Sender {
	s := &Sender{
		creds:     creds,
		projectID: creds.ProjectID,
		tokenURL:  creds.TokenURI,
		sendBase:  defaultSendBase,
		client:    egress.NewClient(Timeout),
		now:       time.Now,
	}
	if opts.ProjectID != "" {
		s.projectID = opts.ProjectID
	}
	if opts.TokenURL != "" {
		s.tokenURL = opts.TokenURL
	}
	if opts.SendBase != "" {
		s.sendBase = strings.TrimRight(opts.SendBase, "/")
	}
	if opts.Client != nil {
		s.client = opts.Client
	}
	if opts.Now != nil {
		s.now = opts.Now
	}
	return s
}

// ProjectID は送信先プロジェクトを返す。
func (s *Sender) ProjectID() string { return s.projectID }

func (s *Sender) accessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cachedToken != "" && s.now().Before(s.expiresAt) {
		return s.cachedToken, nil
	}
	jwt, err := s.signedJWT()
	if err != nil {
		return "", err
	}
	form := "grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Ajwt-bearer&assertion=" + jwt
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(form))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("oauth token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oauth token request: status %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.AccessToken == "" {
		return "", errors.New("oauth token request: invalid response")
	}
	ttl := out.ExpiresIn
	if ttl <= 60 {
		ttl = 3600
	}
	s.cachedToken = out.AccessToken
	// 期限の 1 分前に失効扱いにして、送信中の失効を避ける。
	s.expiresAt = s.now().Add(time.Duration(ttl-60) * time.Second)
	return s.cachedToken, nil
}

func (s *Sender) signedJWT() (string, error) {
	now := s.now()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims := map[string]any{
		"iss":   s.creds.ClientEmail,
		"scope": messagingScope,
		"aud":   s.tokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(claimsJSON)
	unsigned := header + "." + payload
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.creds.PrivateKey, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Message は 1 件の通知。DataOnly が true の場合は通知ペイロードを付けず
// data だけで送り、端末側のバックグラウンドハンドラに表示・取り消しを委ねる。
type Message struct {
	Title       string
	Body        string
	Data        map[string]string
	DataOnly    bool
	CollapseKey string
}

// Result は端末トークン 1 件への送信結果。
type Result struct {
	Token        string
	Status       int
	Unregistered bool // トークンが失効している(登録を掃除すべき)
	Err          error
}

type sendRequest struct {
	Message struct {
		Token        string            `json:"token"`
		Notification map[string]string `json:"notification,omitempty"`
		Data         map[string]string `json:"data,omitempty"`
		Android      map[string]string `json:"android"`
	} `json:"message"`
}

// Send は各トークンへ通知を送る。1 件の失敗で他を止めない。
func (s *Sender) Send(ctx context.Context, tokens []string, m Message) []Result {
	if len(tokens) == 0 {
		return nil
	}
	results := make([]Result, 0, len(tokens))
	token, err := s.accessToken(ctx)
	if err != nil {
		for _, t := range tokens {
			results = append(results, Result{Token: t, Err: err})
		}
		return results
	}
	url := s.sendBase + "/v1/projects/" + s.projectID + "/messages:send"
	// Web Push と同様に並列送信する。応答しない宛先があっても全体は
	// Timeout で打ち切られ、Webhook への応答を長く止めない。
	results = make([]Result, len(tokens))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, t := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = s.sendOne(ctx, url, token, t, m)
		}()
	}
	wg.Wait()
	return results
}

func (s *Sender) sendOne(ctx context.Context, url, accessToken, deviceToken string, m Message) Result {
	var payload sendRequest
	payload.Message.Token = deviceToken
	payload.Message.Android = map[string]string{"priority": "HIGH"}
	if m.CollapseKey != "" {
		payload.Message.Android["collapse_key"] = m.CollapseKey
	}
	if m.DataOnly {
		// data-only でもバックグラウンド表示に必要な title/body を data に載せる。
		// 元の map を共有しているので、goroutine 間の競合を避けるため複製する。
		data := make(map[string]string, len(m.Data)+2)
		for k, v := range m.Data {
			data[k] = v
		}
		if m.Title != "" {
			data["title"] = m.Title
		}
		if m.Body != "" {
			data["body"] = m.Body
		}
		if len(data) > 0 {
			payload.Message.Data = data
		}
	} else {
		payload.Message.Notification = map[string]string{"title": m.Title, "body": m.Body}
		if len(m.Data) > 0 {
			payload.Message.Data = m.Data
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Result{Token: deviceToken, Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return Result{Token: deviceToken, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := s.client.Do(req)
	if err != nil {
		return Result{Token: deviceToken, Err: fmt.Errorf("fcm send: %w", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	res := Result{Token: deviceToken, Status: resp.StatusCode}
	if resp.StatusCode == http.StatusOK {
		return res
	}
	res.Err = fmt.Errorf("fcm send: status %d", resp.StatusCode)
	if resp.StatusCode == http.StatusNotFound || isUnregistered(body) {
		res.Unregistered = true
	}
	return res
}

// isUnregistered は FCM のエラー応答から失効ステータスを読む。
func isUnregistered(body []byte) bool {
	var e struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				Type      string `json:"@type"`
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return false
	}
	if e.Error.Status == "UNREGISTERED" || e.Error.Status == "NOT_FOUND" {
		return true
	}
	for _, d := range e.Error.Details {
		if d.ErrorCode == "UNREGISTERED" {
			return true
		}
	}
	return false
}
