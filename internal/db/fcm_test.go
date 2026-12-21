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
