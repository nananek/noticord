package db

import (
	"path/filepath"
	"testing"
	"time"
)

func TestFCMTokenLifecycle(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	now := time.Unix(1700000000, 0)
	for _, id := range []string{"dev-1", "dev-2"} {
		if err := CreateDeviceToken(d, DeviceToken{ID: id, TokenHash: "hash-" + id, CreatedAt: now.Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := UpsertFCMToken(d, "dev-1", "fcm-a", now); err != nil {
		t.Fatal(err)
	}
	if err := UpsertFCMToken(d, "dev-1", "fcm-b", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	toks, err := ListFCMTokens(d)
	if err != nil || len(toks) != 1 || toks[0].Token != "fcm-b" {
		t.Fatalf("after update: %+v err=%v", toks, err)
	}
	// 同じ FCM トークンを別端末で登録すると付け替わる。
	if err := UpsertFCMToken(d, "dev-2", "fcm-b", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	toks, _ = ListFCMTokens(d)
	if len(toks) != 1 || toks[0].DeviceTokenID != "dev-2" {
		t.Fatalf("after rebind: %+v", toks)
	}
	if err := DeleteFCMTokenByValue(d, "fcm-b"); err != nil {
		t.Fatal(err)
	}
	toks, _ = ListFCMTokens(d)
	if len(toks) != 0 {
		t.Fatalf("after delete by value: %+v", toks)
	}
	// デバイストークンを消すと FCM 登録も消える。
	if err := UpsertFCMToken(d, "dev-1", "fcm-c", now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteDeviceToken(d, "dev-1"); err != nil {
		t.Fatal(err)
	}
	toks, _ = ListFCMTokens(d)
	if len(toks) != 0 {
		t.Fatalf("after device delete: %+v", toks)
	}
}

func TestActiveNotificationLifecycle(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	now := time.Unix(1700000000, 0)
	for _, id := range []string{"dev-1", "dev-2"} {
		if err := CreateDeviceToken(d, DeviceToken{ID: id, TokenHash: "hash-" + id, CreatedAt: now.Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := UpsertFCMToken(d, "dev-1", "fcm-a", now); err != nil {
		t.Fatal(err)
	}
	if err := UpsertFCMToken(d, "dev-2", "fcm-b", now); err != nil {
		t.Fatal(err)
	}
	for _, dev := range []string{"dev-1", "dev-2"} {
		if err := UpsertActiveNotification(d, dev, "chan-1", now); err != nil {
			t.Fatal(err)
		}
	}
	if err := UpsertActiveNotification(d, "dev-1", "chan-2", now); err != nil {
		t.Fatal(err)
	}
	// 同じ端末・チャンネルは1行にまとまる。
	if err := UpsertActiveNotification(d, "dev-1", "chan-1", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	list, err := ListActiveNotificationTokens(d, "chan-1")
	if err != nil || len(list) != 2 || list[0].Token != "fcm-a" || list[1].Token != "fcm-b" {
		t.Fatalf("list active chan-1: %+v err=%v", list, err)
	}
	if err := DeleteActiveNotificationsByChannel(d, "chan-1"); err != nil {
		t.Fatal(err)
	}
	list, _ = ListActiveNotificationTokens(d, "chan-1")
	if len(list) != 0 {
		t.Fatalf("chan-1 still active: %+v", list)
	}
	list, _ = ListActiveNotificationTokens(d, "chan-2")
	if len(list) != 1 || list[0].DeviceTokenID != "dev-1" {
		t.Fatalf("chan-2 should remain: %+v", list)
	}
	// FCM トークンを消すと、その端末の通知管理も消える。
	if err := DeleteFCMTokenForDevice(d, "dev-1"); err != nil {
		t.Fatal(err)
	}
	list, _ = ListActiveNotificationTokens(d, "chan-2")
	if len(list) != 0 {
		t.Fatalf("active notification survived token delete: %+v", list)
	}
}

func TestFCMDataOnlyCapabilityAndGeneration(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	now := time.Unix(1700000000, 0)
	if err := CreateDeviceToken(d, DeviceToken{ID: "dev-1", TokenHash: "hash", CreatedAt: now.Unix()}); err != nil {
		t.Fatal(err)
	}
	if err := UpsertFCMTokenWithCapability(d, "dev-1", "fcm-a", true, now); err != nil {
		t.Fatal(err)
	}
	toks, err := ListFCMTokens(d)
	if err != nil || len(toks) != 1 || !toks[0].DataOnly {
		t.Fatalf("capability not stored: %+v err=%v", toks, err)
	}
	// 既存の呼び出し(従来端末)は data-only 非対応のまま。
	if err := UpsertFCMToken(d, "dev-1", "fcm-b", now); err != nil {
		t.Fatal(err)
	}
	toks, _ = ListFCMTokens(d)
	if len(toks) != 1 || toks[0].DataOnly {
		t.Fatalf("legacy upsert changed capability: %+v", toks)
	}
	// capability 付きで入れ直すと data-only 対応へ更新される。
	if err := UpsertFCMTokenWithCapability(d, "dev-1", "fcm-b", true, now); err != nil {
		t.Fatal(err)
	}

	gen, err := GetChannelReadGeneration(d, "c1")
	if err != nil || gen != 0 {
		t.Fatalf("initial generation = %d err=%v", gen, err)
	}
	recorded, err := RecordActiveNotificationIfCurrent(d, "dev-1", "fcm-b", "c1", gen, now)
	if err != nil || !recorded {
		t.Fatalf("initial record = %v err=%v", recorded, err)
	}
	newGen, err := BumpChannelReadGeneration(d, "c1", now.Add(time.Second))
	if err != nil || newGen != 1 {
		t.Fatalf("bump generation = %d err=%v", newGen, err)
	}
	if err := DeleteActiveNotificationsByChannel(d, "c1"); err != nil {
		t.Fatal(err)
	}
	// 既読前の世代で完了した送信は管理行を作らない。
	recorded, err = RecordActiveNotificationIfCurrent(d, "dev-1", "fcm-b", "c1", gen, now)
	if err != nil || recorded {
		t.Fatalf("stale record = %v err=%v", recorded, err)
	}
	active, _ := ListActiveNotificationTokens(d, "c1")
	if len(active) != 0 {
		t.Fatalf("stale record left active row: %+v", active)
	}
	recorded, err = RecordActiveNotificationIfCurrent(d, "dev-1", "fcm-b", "c1", newGen, now)
	if err != nil || !recorded {
		t.Fatalf("current record = %v err=%v", recorded, err)
	}
	// トークンが入れ替わっていたら記録しない。
	if err := UpsertFCMTokenWithCapability(d, "dev-1", "fcm-c", true, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteActiveNotificationsByChannel(d, "c1"); err != nil {
		t.Fatal(err)
	}
	recorded, err = RecordActiveNotificationIfCurrent(d, "dev-1", "fcm-b", "c1", newGen, now)
	if err != nil || recorded {
		t.Fatalf("old token record = %v err=%v", recorded, err)
	}
}
