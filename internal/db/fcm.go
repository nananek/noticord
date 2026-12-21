package db

import (
	"database/sql"
	"fmt"
	"time"
)

// FCMToken は端末に紐づく FCM 登録トークン。デバイストークン(アプリ認証)と
// FCM トークンは別物で、こちらは FCM への送信先としてだけ使う。
type FCMToken struct {
	DeviceTokenID string
	Token         string
	UpdatedAt     int64
}

// UpsertFCMToken は端末の FCM トークンを登録・更新する。同じ FCM トークンが
// 別の端末に紐づいていた場合は付け替える(端末の再登録で起こる)。
func UpsertFCMToken(d *sql.DB, deviceTokenID, token string, now time.Time) error {
	if deviceTokenID == "" || token == "" {
		return fmt.Errorf("invalid FCM token")
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM fcm_tokens WHERE fcm_token=? AND device_token_id<>?", token, deviceTokenID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		"INSERT INTO fcm_tokens(device_token_id,fcm_token,updated_at) VALUES(?,?,?) "+
			"ON CONFLICT(device_token_id) DO UPDATE SET fcm_token=excluded.fcm_token, updated_at=excluded.updated_at",
		deviceTokenID, token, now.Unix()); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ListFCMTokens は登録済みの FCM トークンをすべて返す。
func ListFCMTokens(d *sql.DB) ([]FCMToken, error) {
	rows, err := d.Query("SELECT device_token_id,fcm_token,updated_at FROM fcm_tokens ORDER BY updated_at, device_token_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FCMToken{}
	for rows.Next() {
		var t FCMToken
		if err := rows.Scan(&t.DeviceTokenID, &t.Token, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteFCMTokenByValue は FCM トークンの値で登録を消す(失効した送信先の掃除用)。
func DeleteFCMTokenByValue(d *sql.DB, token string) error {
	_, err := d.Exec("DELETE FROM fcm_tokens WHERE fcm_token=?", token)
	return err
}

// DeleteFCMTokenForDevice は端末の FCM 登録を消す。
func DeleteFCMTokenForDevice(d *sql.DB, deviceTokenID string) error {
	_, err := d.Exec("DELETE FROM fcm_tokens WHERE device_token_id=?", deviceTokenID)
	return err
}
