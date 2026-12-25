package db

import (
	"database/sql"
	"fmt"
	"time"
)

// FCMToken は端末に紐づく FCM 登録トークン。デバイストークン(アプリ認証)と
// FCM トークンは別物で、こちらは FCM への送信先としてだけ使う。
// DataOnly は data-only 通知を端末側で表示・取り消しできるアプリかを表す。
type FCMToken struct {
	DeviceTokenID string
	Token         string
	UpdatedAt     int64
	DataOnly      bool
}

// UpsertFCMToken は端末の FCM トークンを登録・更新する。同じ FCM トークンが
// 別の端末に紐づいていた場合は付け替える(端末の再登録で起こる)。
// 従来の呼び出しは data-only 非対応として扱う。
func UpsertFCMToken(d *sql.DB, deviceTokenID, token string, now time.Time) error {
	return UpsertFCMTokenWithCapability(d, deviceTokenID, token, false, now)
}

// UpsertFCMTokenWithCapability は data-only 通知への対応可否も一緒に保存する。
func UpsertFCMTokenWithCapability(d *sql.DB, deviceTokenID, token string, dataOnly bool, now time.Time) error {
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
		"INSERT INTO fcm_tokens(device_token_id,fcm_token,updated_at,data_only) VALUES(?,?,?,?) "+
			"ON CONFLICT(device_token_id) DO UPDATE SET fcm_token=excluded.fcm_token, updated_at=excluded.updated_at, data_only=excluded.data_only",
		deviceTokenID, token, now.Unix(), b2i(dataOnly)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ListFCMTokens は登録済みの FCM トークンをすべて返す。
func ListFCMTokens(d *sql.DB) ([]FCMToken, error) {
	rows, err := d.Query("SELECT device_token_id,fcm_token,updated_at,data_only FROM fcm_tokens ORDER BY updated_at, device_token_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FCMToken{}
	for rows.Next() {
		var t FCMToken
		var dataOnly int
		if err := rows.Scan(&t.DeviceTokenID, &t.Token, &t.UpdatedAt, &dataOnly); err != nil {
			return nil, err
		}
		t.DataOnly = dataOnly != 0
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

// BumpChannelReadGeneration はチャンネルの既読世代を進め、新しい世代を返す。
// 読み取りと FCM 送信が競合したとき、送信後にこの世代を再確認して通知を
// 取り消すために使う。
func BumpChannelReadGeneration(d *sql.DB, channelID string, now time.Time) (int64, error) {
	if channelID == "" {
		return 0, fmt.Errorf("invalid channel")
	}
	tx, err := d.Begin()
	if err != nil {
		return 0, err
	}
	var gen int64
	err = tx.QueryRow("SELECT generation FROM channel_reads WHERE channel_id=?", channelID).Scan(&gen)
	if err != nil && err != sql.ErrNoRows {
		_ = tx.Rollback()
		return 0, err
	}
	if err == sql.ErrNoRows {
		gen = 1
		if _, err := tx.Exec(
			"INSERT INTO channel_reads(channel_id,generation,updated_at) VALUES(?,?,?)",
			channelID, gen, now.Unix()); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
	} else {
		gen++
		if _, err := tx.Exec(
			"UPDATE channel_reads SET generation=?, updated_at=? WHERE channel_id=?",
			gen, now.Unix(), channelID); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return gen, nil
}

// GetChannelReadGeneration は現在の既読世代を返す(未記録なら 0)。
func GetChannelReadGeneration(d *sql.DB, channelID string) (int64, error) {
	var gen int64
	err := d.QueryRow("SELECT generation FROM channel_reads WHERE channel_id=?", channelID).Scan(&gen)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return gen, err
}

// RecordActiveNotificationIfCurrent は送信前の既読世代のままなら表示中通知を
// 記録する。送信中に既読が進んだ場合やトークンが入れ替わった場合は false を返し、
// 呼び出し側が取り消しを送る。
func RecordActiveNotificationIfCurrent(d *sql.DB, deviceTokenID, token, channelID string, expectedGen int64, now time.Time) (bool, error) {
	if deviceTokenID == "" || token == "" || channelID == "" {
		return false, fmt.Errorf("invalid active notification")
	}
	tx, err := d.Begin()
	if err != nil {
		return false, err
	}
	var gen int64
	err = tx.QueryRow("SELECT generation FROM channel_reads WHERE channel_id=?", channelID).Scan(&gen)
	if err == sql.ErrNoRows {
		gen = 0
	} else if err != nil {
		_ = tx.Rollback()
		return false, err
	}
	if gen != expectedGen {
		_ = tx.Rollback()
		return false, nil
	}
	var one int
	err = tx.QueryRow("SELECT 1 FROM fcm_tokens WHERE device_token_id=? AND fcm_token=?", deviceTokenID, token).Scan(&one)
	if err == sql.ErrNoRows {
		_ = tx.Rollback()
		return false, nil
	}
	if err != nil {
		_ = tx.Rollback()
		return false, err
	}
	if _, err := tx.Exec(
		"INSERT INTO active_notifications(device_token_id,channel_id,updated_at) VALUES(?,?,?) "+
			"ON CONFLICT(device_token_id,channel_id) DO UPDATE SET updated_at=excluded.updated_at",
		deviceTokenID, channelID, now.Unix()); err != nil {
		_ = tx.Rollback()
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// DeleteActiveNotificationForDeviceChannel は取り消しを送れた端末の行だけ消す。
// 失敗した端末の行は残し、次の既読機会で再試行できるようにする。
func DeleteActiveNotificationForDeviceChannel(d *sql.DB, deviceTokenID, channelID string) error {
	_, err := d.Exec("DELETE FROM active_notifications WHERE device_token_id=? AND channel_id=?", deviceTokenID, channelID)
	return err
}

// ListActiveNotificationTokens は指定チャンネルの通知を表示中かもしれない
// FCM 登録(現在も有効なトークンだけ)を返す。
func ListActiveNotificationTokens(d *sql.DB, channelID string) ([]FCMToken, error) {
	rows, err := d.Query(
		`SELECT a.device_token_id, f.fcm_token, f.updated_at, f.data_only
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
		var dataOnly int
		if err := rows.Scan(&t.DeviceTokenID, &t.Token, &t.UpdatedAt, &dataOnly); err != nil {
			return nil, err
		}
		t.DataOnly = dataOnly != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteActiveNotificationsByChannel はチャンネルの通知管理行をすべて消す。
func DeleteActiveNotificationsByChannel(d *sql.DB, channelID string) error {
	_, err := d.Exec("DELETE FROM active_notifications WHERE channel_id=?", channelID)
	return err
}
