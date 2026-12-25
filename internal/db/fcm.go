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
	// 同じ FCM トークンが別端末に付け替わる場合、旧端末の未読通知は
	// このトークンではもう消せないため管理から外す。
	if _, err := tx.Exec(
		"DELETE FROM active_notifications WHERE device_token_id IN (SELECT device_token_id FROM fcm_tokens WHERE fcm_token=? AND device_token_id<>?)",
		token, deviceTokenID); err != nil {
		_ = tx.Rollback()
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
// そのトークンに紐づく表示中の通知管理も一緒に消す。
func DeleteFCMTokenByValue(d *sql.DB, token string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(
		"DELETE FROM active_notifications WHERE device_token_id IN (SELECT device_token_id FROM fcm_tokens WHERE fcm_token=?)",
		token); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec("DELETE FROM fcm_tokens WHERE fcm_token=?", token); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// DeleteFCMTokenForDevice は端末の FCM 登録を消す。
func DeleteFCMTokenForDevice(d *sql.DB, deviceTokenID string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM active_notifications WHERE device_token_id=?", deviceTokenID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec("DELETE FROM fcm_tokens WHERE device_token_id=?", deviceTokenID); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// UpsertActiveNotification は端末が表示中の FCM 通知をチャンネル単位で記録する。
// 同じ端末・チャンネルの通知は tag で置き換わるため、行も1件に保つ。
func UpsertActiveNotification(d *sql.DB, deviceTokenID, channelID string, now time.Time) error {
	if deviceTokenID == "" || channelID == "" {
		return fmt.Errorf("invalid active notification")
	}
	_, err := d.Exec(
		"INSERT INTO active_notifications(device_token_id,channel_id,updated_at) VALUES(?,?,?) "+
			"ON CONFLICT(device_token_id,channel_id) DO UPDATE SET updated_at=excluded.updated_at",
		deviceTokenID, channelID, now.Unix())
	return err
}

// ListActiveNotificationTokens は指定チャンネルの通知を表示中かもしれない
// FCM 登録(現在も有効なトークンだけ)を返す。
func ListActiveNotificationTokens(d *sql.DB, channelID string) ([]FCMToken, error) {
	rows, err := d.Query(
		`SELECT a.device_token_id, f.fcm_token, f.updated_at
		 FROM active_notifications a
		 JOIN fcm_tokens f ON f.device_token_id = a.device_token_id
		 WHERE a.channel_id=?
		 ORDER BY a.device_token_id`, channelID)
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

// DeleteActiveNotificationsByChannel はチャンネルの通知を既読にしたときの
// 管理行を消す。
func DeleteActiveNotificationsByChannel(d *sql.DB, channelID string) error {
	_, err := d.Exec("DELETE FROM active_notifications WHERE channel_id=?", channelID)
	return err
}
