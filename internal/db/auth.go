package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// ---- sessions ----

// Session は永続化した管理画面セッション。TokenHash は Cookie トークンの SHA-256 hex。
type Session struct {
	TokenHash  string
	AuthMethod string // "password" または "passkey"
	CreatedAt  int64
	LastUsedAt int64
	ExpiresAt  int64
}

// CreateSession はセッションを保存する。
func CreateSession(d *sql.DB, tokenHash, authMethod string, now time.Time, ttl time.Duration) error {
	if tokenHash == "" || authMethod == "" || ttl <= 0 {
		return fmt.Errorf("invalid session")
	}
	created := now.Unix()
	_, err := d.Exec(
		"INSERT INTO sessions(token_hash,auth_method,created_at,last_used_at,expires_at) VALUES(?,?,?,?,?)",
		tokenHash, authMethod, created, created, now.Add(ttl).Unix())
	return err
}

// GetSession は有効なセッションを返す。期限切れは削除して nil を返す。
func GetSession(d *sql.DB, tokenHash string, now time.Time) (*Session, error) {
	if tokenHash == "" {
		return nil, nil
	}
	var s Session
	err := d.QueryRow(
		"SELECT token_hash,auth_method,created_at,last_used_at,expires_at FROM sessions WHERE token_hash=?",
		tokenHash).Scan(&s.TokenHash, &s.AuthMethod, &s.CreatedAt, &s.LastUsedAt, &s.ExpiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if s.ExpiresAt <= now.Unix() {
		if _, err := d.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return &s, nil
}

// TouchSession は最終利用時刻を更新する。
func TouchSession(d *sql.DB, tokenHash string, now time.Time) error {
	_, err := d.Exec("UPDATE sessions SET last_used_at=? WHERE token_hash=?", now.Unix(), tokenHash)
	return err
}

// DeleteSession はセッションを失効させる。
func DeleteSession(d *sql.DB, tokenHash string) error {
	_, err := d.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash)
	return err
}

// DeleteExpiredSessions は期限切れのセッションを掃除する。
func DeleteExpiredSessions(d *sql.DB, now time.Time) (int64, error) {
	res, err := d.Exec("DELETE FROM sessions WHERE expires_at <= ?", now.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---- WebAuthn ceremonies ----

// Ceremony は登録/ログインの ceremony 状態。Data は webauthn.SessionData などの JSON。
type Ceremony struct {
	TokenHash   string
	Kind        string // "register" または "login"
	SessionHash string // 登録時: 開始したセッションの TokenHash
	Data        string
	CreatedAt   int64
	ExpiresAt   int64
}

// CreateCeremony は ceremony を保存する。
func CreateCeremony(d *sql.DB, c Ceremony) error {
	if c.TokenHash == "" || c.Kind == "" || c.Data == "" || c.ExpiresAt <= 0 {
		return fmt.Errorf("invalid ceremony")
	}
	_, err := d.Exec(
		"INSERT INTO webauthn_ceremonies(token_hash,kind,session_hash,data,created_at,expires_at) VALUES(?,?,?,?,?,?)",
		c.TokenHash, c.Kind, c.SessionHash, c.Data, c.CreatedAt, c.ExpiresAt)
	return err
}

// ConsumeCeremony は ceremony を1回だけ取り出す。期限切れ・不在なら nil を返し、
// どちらの場合も行は残さない(再利用不可)。
func ConsumeCeremony(d *sql.DB, tokenHash string, now time.Time) (*Ceremony, error) {
	if tokenHash == "" {
		return nil, nil
	}
	tx, err := d.Begin()
	if err != nil {
		return nil, err
	}
	var c Ceremony
	err = tx.QueryRow(
		"SELECT token_hash,kind,session_hash,data,created_at,expires_at FROM webauthn_ceremonies WHERE token_hash=?",
		tokenHash).Scan(&c.TokenHash, &c.Kind, &c.SessionHash, &c.Data, &c.CreatedAt, &c.ExpiresAt)
	if err == sql.ErrNoRows {
		_ = tx.Rollback()
		return nil, nil
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM webauthn_ceremonies WHERE token_hash=?", tokenHash); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if c.ExpiresAt <= now.Unix() {
		return nil, nil
	}
	return &c, nil
}

// DeleteExpiredCeremonies は期限切れの ceremony を掃除する。
func DeleteExpiredCeremonies(d *sql.DB, now time.Time) (int64, error) {
	res, err := d.Exec("DELETE FROM webauthn_ceremonies WHERE expires_at <= ?", now.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---- passkeys ----

// Passkey は保存した WebAuthn credential。
type Passkey struct {
	ID             string
	CredentialID   []byte
	PublicKey      []byte
	Transports     []string
	SignCount      uint32
	Flags          uint32
	BackupEligible bool
	BackupState    bool
	AAGUID         []byte
	Name           string
	CreatedAt      int64
	LastUsedAt     int64
}

const passkeyCols = "id,credential_id,public_key,transports,sign_count,flags,backup_eligible,backup_state,aaguid,name,created_at,last_used_at"

func scanPasskey(sc interface{ Scan(...any) error }) (Passkey, error) {
	var p Passkey
	var transports string
	var signCount int64
	var flags int64
	var be, bs int
	err := sc.Scan(&p.ID, &p.CredentialID, &p.PublicKey, &transports, &signCount, &flags, &be, &bs,
		&p.AAGUID, &p.Name, &p.CreatedAt, &p.LastUsedAt)
	if err != nil {
		return p, err
	}
	p.SignCount = uint32(signCount)
	p.Flags = uint32(flags)
	p.BackupEligible = be != 0
	p.BackupState = bs != 0
	if transports != "" {
		if err := json.Unmarshal([]byte(transports), &p.Transports); err != nil {
			return p, fmt.Errorf("decode passkey transports: %w", err)
		}
	}
	if p.Transports == nil {
		p.Transports = []string{}
	}
	return p, nil
}

// ListPasskeys は保存済みパスキーを作成順で返す。
func ListPasskeys(d *sql.DB) ([]Passkey, error) {
	rows, err := d.Query("SELECT " + passkeyCols + " FROM passkeys ORDER BY created_at, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Passkey{}
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPasskeyByID は内部 ID で1件取得する。無ければ (nil, nil)。
func GetPasskeyByID(d *sql.DB, id string) (*Passkey, error) {
	p, err := scanPasskey(d.QueryRow("SELECT "+passkeyCols+" FROM passkeys WHERE id=?", id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// GetPasskeyByCredentialID は WebAuthn credential ID で1件取得する。無ければ (nil, nil)。
func GetPasskeyByCredentialID(d *sql.DB, credentialID []byte) (*Passkey, error) {
	p, err := scanPasskey(d.QueryRow("SELECT "+passkeyCols+" FROM passkeys WHERE credential_id=?", credentialID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// InsertPasskey は新しいパスキーを保存する。
func InsertPasskey(d *sql.DB, p Passkey) error {
	transports, err := json.Marshal(p.Transports)
	if err != nil {
		return err
	}
	if p.Transports == nil {
		transports = []byte("[]")
	}
	_, err = d.Exec(
		"INSERT INTO passkeys("+passkeyCols+") VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
		p.ID, p.CredentialID, p.PublicKey, string(transports), p.SignCount, p.Flags, b2i(p.BackupEligible), b2i(p.BackupState),
		p.AAGUID, p.Name, p.CreatedAt, p.LastUsedAt)
	return err
}

// UpdatePasskeyUsage はログイン成功時のカウンタ・フラグ・最終利用時刻を更新する。
func UpdatePasskeyUsage(d *sql.DB, id string, signCount uint32, flags uint32, backupEligible, backupState bool, lastUsed int64) error {
	_, err := d.Exec(
		"UPDATE passkeys SET sign_count=?, flags=?, backup_eligible=?, backup_state=?, last_used_at=? WHERE id=?",
		signCount, flags, b2i(backupEligible), b2i(backupState), lastUsed, id)
	return err
}

// RenamePasskey は表示名を変更する。
func RenamePasskey(d *sql.DB, id, name string) error {
	_, err := d.Exec("UPDATE passkeys SET name=? WHERE id=?", name, id)
	return err
}

// DeletePasskey はパスキーを削除する。
func DeletePasskey(d *sql.DB, id string) error {
	_, err := d.Exec("DELETE FROM passkeys WHERE id=?", id)
	return err
}

// EnsurePasskeyUserHandle は WebAuthn の user handle(32 バイト乱数)を config に永続化して返す。
// 複数プロセスが同時に呼んでも最初の値で確定する。
func EnsurePasskeyUserHandle(d *sql.DB) ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(b)
	if _, err := d.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('passkey_user_handle',?)", encoded); err != nil {
		return nil, err
	}
	v, err := GetConfig(d, "passkey_user_handle")
	if err != nil {
		return nil, err
	}
	decoded, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(decoded) != 32 {
		return nil, fmt.Errorf("config passkey_user_handle is not a 32-byte base64url value")
	}
	return decoded, nil
}
