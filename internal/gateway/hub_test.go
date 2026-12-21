package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"

	"noticord/internal/db"
)

func TestBotByTokenAcceptsBotPrefix(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	sum := sha256.Sum256([]byte("plain-token"))
	bot, err := db.CreateBot(d, "e2e-bot", hex.EncodeToString(sum[:]), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	h := &Hub{db: d}
	if got := h.botByToken("plain-token"); got == nil || got.ID != bot.ID {
		t.Errorf("raw token: got %v", got)
	}
	if got := h.botByToken("Bot plain-token"); got == nil || got.ID != bot.ID {
		t.Errorf("Bot-prefixed token: got %v", got)
	}
	if got := h.botByToken("Bot wrong-token"); got != nil {
		t.Errorf("wrong token: got %v", got)
	}
}
