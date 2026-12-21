// Package config は環境変数からの設定読み出しをまとめる。
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"unicode"

	"noticord/internal/auth"
)

// Env は環境変数を返し、未設定/空なら def を返す。
func Env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Admin は画面サーバー兼受信処理の設定。DB・VAPID・Web Push 送信をすべて所有する。
type Admin struct {
	DBPath         string // SQLite ファイルパス
	Listen         string // PWA/管理 API の TCP 待ち受け(tailscale netns 上)
	IngestSocket   string // Discord 互換受信を listen する UDS パス(Webhook ノードが接続)
	Username       string // 管理画面ログインユーザー名(必須)
	PasswordHash   string // Argon2id PHC 文字列(必須)
	LegacyPassword string // 旧 NOTICORD_ADMIN_PASSWORD(設定されていたら起動拒否)
	OriginRaw      string // NOTICORD_ORIGIN の元の値
	Origin         string // 正規化済み WebAuthn origin。未設定・不正なら空
	RPID           string // WebAuthn RP ID。Origin から派生または NOTICORD_RP_ID。不正なら空
	VAPIDSubject   string // VAPID subject (mailto: など)
	PublicURL      string // Webhook ノードで公開する webhook のベース URL
	KeepMessages   int    // 履歴の最大保持件数(0で無制限)
	FCMEnabled     bool   // FCM 送信を有効にするか(NOTICORD_FCM_ENABLED。既定は無効)
	FCMCredentials string // サービスアカウント JSON のパス(NOTICORD_FCM_CREDENTIALS_FILE)
	FCMProjectID   string // 送信先プロジェクトの上書き(NOTICORD_FCM_PROJECT_ID。任意)
	Debug          bool   // 受信・プッシュ送信の詳細ログを出すか(NOTICORD_DEBUG)
	Lang           string // UI 言語 "en"/"ja"(NOTICORD_LANG。未知の値は en へ倒す)
}

// LoadAdmin は環境変数から設定を読む。値の妥当性は Validate で確認する。
func LoadAdmin() Admin {
	a := Admin{
		DBPath:         Env("NOTICORD_DB", "/data/noticord.db"),
		Listen:         Env("NOTICORD_LISTEN", "127.0.0.1:8080"),
		IngestSocket:   Env("NOTICORD_INGEST_SOCKET", "/run/noticord/ingest.sock"),
		Username:       strings.TrimSpace(os.Getenv("NOTICORD_ADMIN_USERNAME")),
		PasswordHash:   strings.TrimSpace(os.Getenv("NOTICORD_ADMIN_PASSWORD_HASH")),
		LegacyPassword: os.Getenv("NOTICORD_ADMIN_PASSWORD"),
		OriginRaw:      strings.TrimSpace(os.Getenv("NOTICORD_ORIGIN")),
		VAPIDSubject:   Env("NOTICORD_VAPID_SUBJECT", "mailto:admin@example.com"),
		PublicURL:      strings.TrimRight(Env("NOTICORD_PUBLIC_URL", ""), "/"),
		KeepMessages:   1000,
		FCMEnabled:     Truthy(Env("NOTICORD_FCM_ENABLED", "")),
		FCMCredentials: strings.TrimSpace(os.Getenv("NOTICORD_FCM_CREDENTIALS_FILE")),
		FCMProjectID:   strings.TrimSpace(os.Getenv("NOTICORD_FCM_PROJECT_ID")),
		Debug:          Truthy(Env("NOTICORD_DEBUG", "")),
		Lang:           NormalizeLang(Env("NOTICORD_LANG", "en")),
	}
	a.Origin, _ = NormalizeOrigin(a.OriginRaw)
	a.RPID = resolveRPID(a.Origin, strings.TrimSpace(os.Getenv("NOTICORD_RP_ID")))
	return a
}

// Validate は起動に必要な設定を検証する。認証なしモードは存在しない。
func (a Admin) Validate() error {
	if strings.TrimSpace(a.LegacyPassword) != "" {
		return errors.New("NOTICORD_ADMIN_PASSWORD (plaintext) is no longer supported; remove it, generate an Argon2id hash with `admin hash-password` (or `go run ./cmd/admin hash-password`), set NOTICORD_ADMIN_USERNAME and NOTICORD_ADMIN_PASSWORD_HASH in .env, and restart")
	}
	if a.Username == "" {
		return errors.New("NOTICORD_ADMIN_USERNAME is required")
	}
	if !validUsername(a.Username) {
		return errors.New("NOTICORD_ADMIN_USERNAME is invalid (must be 1-128 characters without control characters)")
	}
	if a.PasswordHash == "" {
		return errors.New("NOTICORD_ADMIN_PASSWORD_HASH is required; generate an Argon2id hash with `admin hash-password` and put the single-quoted output in .env")
	}
	if _, err := auth.ParseHash(a.PasswordHash); err != nil {
		return fmt.Errorf("NOTICORD_ADMIN_PASSWORD_HASH is invalid: %w", err)
	}
	if a.FCMEnabled && a.FCMCredentials == "" {
		return errors.New("NOTICORD_FCM_CREDENTIALS_FILE is required when NOTICORD_FCM_ENABLED is set")
	}
	return nil
}

func validUsername(s string) bool {
	if len(s) == 0 || len(s) > 128 || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// PasskeyAvailable は WebAuthn パスキーを有効にできる設定か返す。
func (a Admin) PasskeyAvailable() bool {
	return a.Origin != "" && a.RPID != ""
}

// NormalizeOrigin は WebAuthn の origin として使える URL を scheme://host[:port] に正規化する。
// HTTPS のみ許可し、開発用に loopback の http だけを許す。パス・クエリ等は拒否する。
func NormalizeOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("origin must not contain userinfo, query or fragment")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("origin must not contain a path")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(u.Hostname())) {
		return "", errors.New("origin must use https")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", errors.New("origin must have a host")
	}
	if u.Port() != "" {
		// net/url はポートの数値妥当性を検査しないため確認する。
		if _, err := net.LookupPort("tcp", u.Port()); err != nil {
			// LookupPort は /etc/services を使わず数値も検証するが、環境差を避ける。
			if !numericPort(u.Port()) {
				return "", errors.New("invalid origin port")
			}
		}
	}
	port := u.Port()
	if port != "" {
		return scheme + "://" + host + ":" + port, nil
	}
	return scheme + "://" + host, nil
}

func numericPort(p string) bool {
	if p == "" || len(p) > 5 {
		return false
	}
	n := 0
	for _, r := range p {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
	}
	return n > 0 && n <= 65535
}

func isLoopbackHost(h string) bool {
	h = strings.ToLower(h)
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func resolveRPID(origin, override string) string {
	if origin == "" {
		return ""
	}
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || net.ParseIP(host) != nil {
		// IP リテラルは RP ID にできない(localhost はホスト名なので通る)。
		return ""
	}
	rp := host
	if override != "" {
		rp = strings.ToLower(strings.TrimSpace(override))
	}
	if !validRPID(rp, host) {
		return ""
	}
	return rp
}

func validRPID(rp, originHost string) bool {
	if rp == "" || len(rp) > 253 || strings.ContainsAny(rp, "/:?#@ \t\r\n") {
		return false
	}
	if rp != originHost && !strings.HasSuffix(originHost, "."+rp) {
		return false
	}
	for _, label := range strings.Split(rp, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// NormalizeLang は対応言語(en/ja)に丸める。未対応の値はすべて en。
func NormalizeLang(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "ja", "ja-jp", "jp", "japanese":
		return "ja"
	default:
		return "en"
	}
}

// Truthy は環境変数文字列を真偽に解釈する(1/true/yes/on を真)。
func Truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
