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
