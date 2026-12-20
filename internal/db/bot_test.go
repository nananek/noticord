package db

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
)

func TestOpenMigratesLegacyBotTokenToDefaultBot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-bot.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := LoadBotIdentity(d)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("legacy-bot-token"))
	hash := hex.EncodeToString(sum[:])

	// 旧バージョン相当の状態(config に単一トークン、bots 行なし)を作る。
	for _, q := range []string{
		"DELETE FROM bots",
		"DELETE FROM config WHERE key='bot_default_initialized'",
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Exec("INSERT OR REPLACE INTO config(key,value) VALUES('bot_token_hash',?)", hash); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("INSERT OR REPLACE INTO config(key,value) VALUES('bot_token_issued_at','1700000000')"); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	bot, err := GetDefaultBot(d)
	if err != nil || bot == nil {
		t.Fatalf("default bot = %#v, %v", bot, err)
	}
	if bot.ID != ids.ApplicationID || bot.Name != "noticord" || !bot.IsDefault {
		t.Fatalf("migrated default bot = %#v, want id=%s name=noticord", bot, ids.ApplicationID)
	}
	if bot.TokenHash != hash || bot.TokenIssuedAt != 1700000000 {
		t.Fatalf("migrated token = %q issued=%d", bot.TokenHash, bot.TokenIssuedAt)
	}
	found, err := GetBotByTokenHash(d, hash)
	if err != nil || found == nil || found.ID != ids.ApplicationID {
		t.Fatalf("legacy token lookup = %#v, %v", found, err)
	}
	if v, _ := GetConfig(d, "bot_token_hash"); v != "" {
		t.Fatalf("legacy config token was not cleared: %q", v)
	}
}

func TestBotsCRUDKeepsTokenHashOnly(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	b, err := CreateBot(d, "first", "hash-1", 100, 200)
	if err != nil || b == nil {
		t.Fatalf("create = %#v, %v", b, err)
	}
	if b.ID == "" || b.Name != "first" || b.TokenHash != "hash-1" || b.IsDefault {
		t.Fatalf("created bot = %#v", b)
	}
	if err := RenameBot(d, b.ID, "second"); err != nil {
		t.Fatal(err)
	}
	if err := SetBotTokenHashByID(d, b.ID, "hash-2", 300); err != nil {
		t.Fatal(err)
	}
	got, err := GetBot(d, b.ID)
	if err != nil || got == nil || got.Name != "second" || got.TokenHash != "hash-2" || got.TokenIssuedAt != 300 {
		t.Fatalf("updated bot = %#v, %v", got, err)
	}
	if old, _ := GetBotByTokenHash(d, "hash-1"); old != nil {
		t.Fatalf("old token hash still resolves: %#v", old)
	}
	list, err := ListBots(d)
	if err != nil || len(list) != 2 || !list[0].IsDefault {
		t.Fatalf("list = %#v, %v", list, err)
	}
	if err := DeleteBot(d, b.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := GetBot(d, b.ID); got != nil {
		t.Fatalf("deleted bot still exists: %#v", got)
	}
	if gone, _ := GetBotByTokenHash(d, "hash-2"); gone != nil {
		t.Fatalf("deleted bot token still resolves: %#v", gone)
	}
}
