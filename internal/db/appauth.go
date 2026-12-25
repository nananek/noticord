package db

import (
	"database/sql"
	"fmt"
	"time"
)

// ---- アプリ認証コード ----

// CreateAppAuthCode は1回限りのアプリ認証コードのハッシュを保存する。
// 平文のコードは保存しない。
func CreateAppAuthCode(d *sql.DB, codeHash string, now time.Time, ttl time.Duration) error {
	if codeHash == "" || ttl <= 0 {
		return fmt.Errorf("invalid app auth code")
	}
	_, err := d.Exec(
		"INSERT INTO app_auth_codes(code_hash,created_at,expires_at) VALUES(?,?,?)",
		codeHash, now.Unix(), now.Add(ttl).Unix())
	return err
}

// ConsumeAppAuthCode はコードを1回だけ消費する。期限切れ・不在なら false を返し、
// どちらの場合も行は残さない(再利用不可)。
func ConsumeAppAuthCode(d *sql.DB, codeHash string, now time.Time) (bool, error) {
	if codeHash == "" {
		return false, nil
	}
	tx, err := d.Begin()
	if err != nil {
		return false, err
	}
	var expiresAt int64
	err = tx.QueryRow("SELECT expires_at FROM app_auth_codes WHERE code_hash=?", codeHash).Scan(&expiresAt)
	if err == sql.ErrNoRows {
		_ = tx.Rollback()
		return false, nil
	}
	if err != nil {
		_ = tx.Rollback()
		return false, err
	}
	if _, err := tx.Exec("DELETE FROM app_auth_codes WHERE code_hash=?", codeHash); err != nil {
		_ = tx.Rollback()
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return expiresAt > now.Unix(), nil
}

// DeleteExpiredAppAuthCodes は期限切れのアプリ認証コードを掃除する。
func DeleteExpiredAppAuthCodes(d *sql.DB, now time.Time) (int64, error) {
	res, err := d.Exec("DELETE FROM app_auth_codes WHERE expires_at <= ?", now.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---- デバイストークン ----

// DeviceToken はアプリ(端末)に発行したデバイストークン。
// TokenHash は平文トークンの SHA-256 hex で、平文は保存しない。
type DeviceToken struct {
	ID         string
	TokenHash  string
	DeviceName string
	CreatedAt  int64
	LastUsedAt int64
}

// CreateDeviceToken はデバイストークンを保存する。
func CreateDeviceToken(d *sql.DB, t DeviceToken) error {
	if t.ID == "" || t.TokenHash == "" {
		return fmt.Errorf("invalid device token")
	}
	_, err := d.Exec(
		"INSERT INTO device_tokens(id,token_hash,device_name,created_at,last_used_at) VALUES(?,?,?,?,?)",
		t.ID, t.TokenHash, t.DeviceName, t.CreatedAt, t.LastUsedAt)
	return err
}

// GetDeviceTokenByHash はトークンハッシュから端末を引く。無ければ nil を返す。
func GetDeviceTokenByHash(d *sql.DB, tokenHash string) (*DeviceToken, error) {
	if tokenHash == "" {
		return nil, nil
	}
	var t DeviceToken
	err := d.QueryRow(
		"SELECT id,token_hash,device_name,created_at,last_used_at FROM device_tokens WHERE token_hash=?",
		tokenHash).Scan(&t.ID, &t.TokenHash, &t.DeviceName, &t.CreatedAt, &t.LastUsedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// TouchDeviceToken は最終利用時刻を更新する。
func TouchDeviceToken(d *sql.DB, id string, now time.Time) error {
	_, err := d.Exec("UPDATE device_tokens SET last_used_at=? WHERE id=?", now.Unix(), id)
	return err
}

// ListDeviceTokens は端末を新しい順に列挙する。
func ListDeviceTokens(d *sql.DB) ([]DeviceToken, error) {
	rows, err := d.Query(
		"SELECT id,token_hash,device_name,created_at,last_used_at FROM device_tokens ORDER BY created_at DESC, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeviceToken{}
	for rows.Next() {
		var t DeviceToken
		if err := rows.Scan(&t.ID, &t.TokenHash, &t.DeviceName, &t.CreatedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteDeviceToken はデバイストークンを失効させる(行を消すので即座に使えなくなる)。
// 紐づく FCM 登録も一緒に消す。
func DeleteDeviceToken(d *sql.DB, id string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		"DELETE FROM active_notifications WHERE device_token_id=?",
		"DELETE FROM fcm_tokens WHERE device_token_id=?",
		"DELETE FROM device_tokens WHERE id=?",
	} {
		if _, err := tx.Exec(q, id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}
