package db

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"
)

func TestOpenMigratesLegacyAttachmentPublicIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
CREATE TABLE messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_id TEXT,
  channel_id TEXT,
  username TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  embeds TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE attachments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  filename TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  content_type TEXT NOT NULL,
  size INTEGER NOT NULL,
  data BLOB NOT NULL,
  created_at INTEGER NOT NULL
);
INSERT INTO messages(id,channel_id,username,embeds,raw,created_at) VALUES(1,'legacy','test','[]','{}',1);
INSERT INTO attachments(id,message_id,filename,content_type,size,data,created_at) VALUES(1,1,'pixel.png','image/png',8,X'89504E470D0A1A0A',1);
`); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	m, err := GetMessage(d, 1)
	if err != nil || m == nil || len(m.Attachments) != 1 {
		t.Fatalf("migrated message = %#v, %v", m, err)
	}
	publicID, err := strconv.ParseInt(m.Attachments[0].PublicID, 10, 64)
	if err != nil || publicID < 100000000000000000 {
		t.Fatalf("invalid migrated public ID %q: %v", m.Attachments[0].PublicID, err)
	}
	a, err := GetAttachment(d, m.Attachments[0].ID)
	if err != nil || a == nil || a.PublicID != m.Attachments[0].PublicID || !bytes.Equal(a.Data, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		t.Fatalf("migrated attachment = %#v, %v", a, err)
	}
}

func TestEnsureSecretIsGeneratedOnceAndPersisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := EnsureSecret(d, "test_secret")
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 {
		t.Fatalf("secret is %d bytes, want 32", len(first))
	}
	again, err := EnsureSecret(d, "test_secret")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, again) {
		t.Fatal("a second call replaced the secret")
	}
	other, err := EnsureSecret(d, "other_secret")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, other) {
		t.Fatal("different keys share a secret")
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	// 再起動後も同じ鍵でなければ、開いたままの画面の署名付き URL が無効になる。
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	reopened, err := EnsureSecret(d, "test_secret")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, reopened) {
		t.Fatal("secret changed across reopen")
	}
}

func TestOpenMarksLegacyMessagesReadOnMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-read.db")
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
CREATE TABLE messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_id TEXT,
  channel_id TEXT,
  username TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  embeds TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
INSERT INTO messages(id,token_id,channel_id,username,embeds,raw,created_at) VALUES(1,'wh','ch','test','[]','{}',12345);
`); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	legacy.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	m, err := GetMessage(d, 1)
	if err != nil || m == nil {
		t.Fatalf("get migrated message: %#v, %v", m, err)
	}
	if m.ReadAt != 12345 {
		t.Fatalf("read_at = %d, want created_at 12345", m.ReadAt)
	}
	if m.Unread {
		t.Fatal("migrated legacy message must not be unread")
	}
	if m.Awaiting {
		t.Fatal("migrated legacy message must not be awaiting")
	}
}

func TestMessageReadUnreadAndAwaiting(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "mailbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	ch, err := CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}

	webhookID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "alert", CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	botID, err := AddMessage(d, Message{AuthorID: "bot", ChannelID: ch.ID, Username: "bot", Content: "question",
		Components: `[{"type":1,"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`, CreatedAt: 101})
	if err != nil {
		t.Fatal(err)
	}
	plainBotID, err := AddMessage(d, Message{AuthorID: "bot", ChannelID: ch.ID, Username: "bot", Content: "plain",
		Components: `[{"type":1,"components":[]}]`, CreatedAt: 102})
	if err != nil {
		t.Fatal(err)
	}

	wm, err := GetMessage(d, webhookID)
	if err != nil || wm == nil {
		t.Fatalf("get webhook message: %#v, %v", wm, err)
	}
	if !wm.Unread || wm.ReadAt != 0 || wm.Awaiting {
		t.Fatalf("webhook message = %+v", wm)
	}
	bm, err := GetMessage(d, botID)
	if err != nil || bm == nil {
		t.Fatalf("get bot message: %#v, %v", bm, err)
	}
	if bm.Unread || !bm.Awaiting || bm.ReadAt != 0 {
		t.Fatalf("bot interactive message = %+v", bm)
	}
	pm, err := GetMessage(d, plainBotID)
	if err != nil || pm == nil || pm.Awaiting || pm.Unread {
		t.Fatalf("plain bot message = %#v, %v", pm, err)
	}

	channels, err := ListChannels(d)
	if err != nil {
		t.Fatalf("list channels: %v", err)
	}
	var alerts *Channel
	for i := range channels {
		if channels[i].ID == ch.ID {
			alerts = &channels[i]
		}
	}
	if alerts == nil || alerts.UnreadCount != 1 || alerts.AwaitingCount != 1 {
		t.Fatalf("channel counts = %+v", alerts)
	}

	if err := MarkMessageRead(d, webhookID, 500); err != nil {
		t.Fatal(err)
	}
	if err := MarkMessageRead(d, webhookID, 600); err != nil {
		t.Fatal(err)
	}
	wm, _ = GetMessage(d, webhookID)
	if wm.ReadAt != 500 || wm.Unread {
		t.Fatalf("after read = %+v", wm)
	}

	// 編集すると awaiting は解除され、コンポーネントが残っていても未対応に戻らない。
	if err := UpdateMessageBody(d, botID, "answered", "[]", bm.Components, "{}", 700); err != nil {
		t.Fatal(err)
	}
	bm, _ = GetMessage(d, botID)
	if bm.Awaiting || bm.EditedAt != 700 {
		t.Fatalf("after bot edit = %+v", bm)
	}

	// チャンネル一括既読は未読 Webhook メッセージだけを既読にする。
	secondID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "second", CreatedAt: 200})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := GetMessage(d, secondID)
	if !before.Unread {
		t.Fatal("new webhook message must be unread")
	}
	if err := MarkChannelMessagesRead(d, ch.ID, 800); err != nil {
		t.Fatal(err)
	}
	after, _ := GetMessage(d, secondID)
	if after.ReadAt != 800 || after.Unread {
		t.Fatalf("after channel read = %+v", after)
	}
	channels, _ = ListChannels(d)
	for _, c := range channels {
		if c.ID == ch.ID && (c.UnreadCount != 0 || c.AwaitingCount != 0) {
			t.Fatalf("channel counts after read = %+v", c)
		}
	}
}

func TestHasInteractiveComponents(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"", false},
		{"[]", false},
		{"null", false},
		{`[{"components":[]}]`, false},
		{`[{"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`, true},
		{`[{"components":[{"type":3,"custom_id":"sel","options":[]}]}]`, true},
	}
	for _, tc := range cases {
		if got := HasInteractiveComponents(tc.raw); got != tc.want {
			t.Errorf("HasInteractiveComponents(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestOpenAddsMailboxIndexesOnLegacyDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-indexes.db")
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
CREATE TABLE messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_id TEXT,
  username TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  embeds TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE tokens (
  id TEXT PRIMARY KEY,
  token TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
INSERT INTO messages(id,username,embeds,raw,created_at) VALUES(1,'test','[]','{}',1);
`); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	legacy.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	want := []string{
		"idx_messages_channel_created",
		"idx_messages_channel_read",
		"idx_messages_channel_awaiting",
		"idx_tokens_channel",
	}
	for _, name := range want {
		var n int
		if err := d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?", name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("index %s not created on migrated DB", name)
		}
	}
}

func TestListMessagesByChannelLoadsAttachmentsInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "attachments.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ch, err := CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	m1, _, err := AddMessageWithAttachments(d, Message{TokenID: "wh", ChannelID: ch.ID, Username: "a", Content: "one", CreatedAt: 100}, []Attachment{
		{Filename: "first.png", ContentType: "image/png", Size: 1, Data: []byte{1}},
		{Filename: "second.png", ContentType: "image/png", Size: 1, Data: []byte{2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := AddMessage(d, Message{TokenID: "wh", ChannelID: ch.ID, Username: "b", Content: "two", CreatedAt: 200})
	if err != nil {
		t.Fatal(err)
	}
	m3, _, err := AddMessageWithAttachments(d, Message{TokenID: "wh", ChannelID: ch.ID, Username: "c", Content: "three", CreatedAt: 300}, []Attachment{
		{Filename: "third.png", ContentType: "image/png", Size: 1, Data: []byte{3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ms, err := ListMessagesByChannel(d, ch.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 3 {
		t.Fatalf("messages = %d", len(ms))
	}
	byID := map[int64]Message{}
	for _, m := range ms {
		byID[m.ID] = m
	}
	if len(byID[m1].Attachments) != 2 || byID[m1].Attachments[0].Filename != "first.png" || byID[m1].Attachments[1].Filename != "second.png" {
		t.Fatalf("m1 attachments = %#v", byID[m1].Attachments)
	}
	if len(byID[m2].Attachments) != 0 || byID[m2].Attachments != nil {
		t.Fatalf("m2 attachments = %#v", byID[m2].Attachments)
	}
	if len(byID[m3].Attachments) != 1 || byID[m3].Attachments[0].Filename != "third.png" {
		t.Fatalf("m3 attachments = %#v", byID[m3].Attachments)
	}
}

func TestDeleteReadMessagesByChannelConditionsAndAttachments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	chA, err := CreateChannel(d, "a", "")
	if err != nil {
		t.Fatal(err)
	}
	chB, err := CreateChannel(d, "b", "")
	if err != nil {
		t.Fatal(err)
	}
	readID, _, err := AddMessageWithAttachments(d, Message{TokenID: "wh", ChannelID: chA.ID, Username: "x", Content: "read", ReadAt: 10, CreatedAt: 1}, []Attachment{
		{Filename: "keep.png", ContentType: "image/png", Size: 1, Data: []byte{1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unreadID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: chA.ID, Username: "x", Content: "unread", ReadAt: 0, CreatedAt: 2})
	if err != nil {
		t.Fatal(err)
	}
	awaitingID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: chA.ID, Username: "x", Content: "awaiting", ReadAt: 10, CreatedAt: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("UPDATE messages SET awaiting=1 WHERE id=?", awaitingID); err != nil {
		t.Fatal(err)
	}
	otherID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: chB.ID, Username: "x", Content: "other", ReadAt: 10, CreatedAt: 4})
	if err != nil {
		t.Fatal(err)
	}
	n, err := DeleteReadMessagesByChannel(d, chA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("deleted = %d, want 1", n)
	}
	if m, _ := GetMessage(d, readID); m != nil {
		t.Fatalf("read message survived: %#v", m)
	}
	if m, _ := GetMessage(d, unreadID); m == nil {
		t.Fatal("unread message was deleted")
	}
	if m, _ := GetMessage(d, awaitingID); m == nil {
		t.Fatal("awaiting message was deleted")
	}
	if m, _ := GetMessage(d, otherID); m == nil {
		t.Fatal("message in another channel was deleted")
	}
	var attachments int
	if err := d.QueryRow("SELECT COUNT(*) FROM attachments WHERE message_id=?", readID).Scan(&attachments); err != nil {
		t.Fatal(err)
	}
	if attachments != 0 {
		t.Fatalf("attachments not cascaded: %d", attachments)
	}
}

func TestMarkMessageUnreadIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unread.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ch, err := CreateChannel(d, "a", "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := AddMessage(d, Message{TokenID: "wh", ChannelID: ch.ID, ReadAt: 100, CreatedAt: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := MarkMessageUnread(d, id); err != nil {
		t.Fatal(err)
	}
	if err := MarkMessageUnread(d, id); err != nil {
		t.Fatal(err)
	}
	m, err := GetMessage(d, id)
	if err != nil || m == nil {
		t.Fatal(err)
	}
	if m.ReadAt != 0 || !m.Unread {
		t.Fatalf("message after unread = %+v", m)
	}
}

func TestOpenArchivesLegacyNotificationsAfterMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-archive.db")
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
CREATE TABLE messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_id TEXT,
  channel_id TEXT,
  username TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  embeds TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
INSERT INTO messages(id,token_id,channel_id,username,embeds,raw,content,created_at) VALUES
  (1,'wh','legacy-ch','webhook','[]','{}','webhook',100),
  (2,'','legacy-ch','bot','[]','{}','bot-empty',200),
  (3,NULL,'legacy-ch','old-bot','[]','{}','bot-null',300);
`); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })

	for id, want := range map[int64]int64{1: 100, 2: 200, 3: 300} {
		m, err := GetMessage(d, id)
		if err != nil || m == nil {
			t.Fatalf("legacy message %d = %#v, %v", id, m, err)
		}
		if m.ReadAt != want {
			t.Fatalf("legacy message %d read_at = %d, want %d", id, m.ReadAt, want)
		}
		if m.Unread {
			t.Fatalf("legacy message %d must not be unread", id)
		}
	}
	nullBot, err := GetMessage(d, 3)
	if err != nil || nullBot == nil || nullBot.TokenID != "" {
		t.Fatalf("NULL token_id was not normalized: %#v, %v", nullBot, err)
	}
	var nullTokenIDs int
	if err := d.QueryRow("SELECT COUNT(*) FROM messages WHERE token_id IS NULL").Scan(&nullTokenIDs); err != nil {
		t.Fatal(err)
	}
	if nullTokenIDs != 0 {
		t.Fatalf("messages with NULL token_id after migration = %d, want 0", nullTokenIDs)
	}

	unreadID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: "legacy-ch", Username: "new", Content: "unread", CreatedAt: 1000})
	if err != nil {
		t.Fatal(err)
	}
	awaitingID, err := AddMessage(d, Message{
		AuthorID: "bot", ChannelID: "legacy-ch", Username: "bot", Content: "question",
		Components: `[{"type":1,"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`,
		CreatedAt:  1001,
	})
	if err != nil {
		t.Fatal(err)
	}

	n, err := DeleteReadMessagesByChannel(d, "legacy-ch")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("deleted = %d, want 3 (legacy webhook/bot/NULL only)", n)
	}
	for _, id := range []int64{1, 2, 3} {
		if m, _ := GetMessage(d, id); m != nil {
			t.Fatalf("legacy message %d survived archive: %#v", id, m)
		}
	}
	if m, _ := GetMessage(d, unreadID); m == nil || !m.Unread {
		t.Fatalf("new unread message was removed or changed: %#v", m)
	}
	if m, _ := GetMessage(d, awaitingID); m == nil || !m.Awaiting {
		t.Fatalf("awaiting message was removed or changed: %#v", m)
	}
}

func TestOpenRecoversPartialReadAtMigration(t *testing.T) {
	t.Run("read_at exists without awaiting or marker", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "partial-read-at.db")
		legacy, err := sql.Open("sqlite", "file:"+path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := legacy.Exec(`
CREATE TABLE messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_id TEXT,
  channel_id TEXT,
  username TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  embeds TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
ALTER TABLE messages ADD COLUMN read_at INTEGER NOT NULL DEFAULT 0;
INSERT INTO messages(id,token_id,channel_id,username,embeds,raw,content,created_at,read_at) VALUES
  (1,'wh','ch','webhook','[]','{}','old',123,0),
  (2,NULL,'ch','bot','[]','{}','old-bot',124,0);
`); err != nil {
			legacy.Close()
			t.Fatal(err)
		}
		legacy.Close()

		d, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for id, want := range map[int64]int64{1: 123, 2: 124} {
			m, err := GetMessage(d, id)
			if err != nil || m == nil {
				t.Fatalf("partial message %d = %#v, %v", id, m, err)
			}
			if m.ReadAt != want {
				t.Fatalf("partial message %d read_at = %d, want %d", id, m.ReadAt, want)
			}
		}
		marker, err := GetConfig(d, messagesReadAtMigrationKey)
		if err != nil || marker == "" {
			t.Fatalf("migration marker = %q, %v", marker, err)
		}

		// マーカー後は再起動しても新着未読を既読に戻さない。
		newID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: "ch", Content: "new", CreatedAt: 500})
		if err != nil {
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
		m, err := GetMessage(d, newID)
		if err != nil || m == nil || m.ReadAt != 0 || !m.Unread {
			t.Fatalf("new unread after migration = %#v, %v", m, err)
		}
	})

	t.Run("both columns exist and marker absent preserves all rows", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "both-columns.db")
		legacy, err := sql.Open("sqlite", "file:"+path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := legacy.Exec(`
CREATE TABLE messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_id TEXT,
  channel_id TEXT,
  username TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  embeds TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
ALTER TABLE messages ADD COLUMN read_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN awaiting INTEGER NOT NULL DEFAULT 0;
INSERT INTO messages(id,token_id,channel_id,username,embeds,raw,content,created_at,read_at,awaiting) VALUES
  (1,'wh','ch','webhook','[]','{}','new-unread',300,0,0),
  (2,'','ch','bot','[]','{}','new-bot',301,0,0),
  (3,'','ch','bot','[]','{}','new-awaiting',302,0,1);
`); err != nil {
			legacy.Close()
			t.Fatal(err)
		}
		legacy.Close()

		d, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		marker, err := GetConfig(d, messagesReadAtMigrationKey)
		if err != nil || marker == "" {
			t.Fatalf("migration marker = %q, %v", marker, err)
		}
		for _, id := range []int64{1, 2, 3} {
			m, err := GetMessage(d, id)
			if err != nil || m == nil {
				t.Fatalf("message %d = %#v, %v", id, m, err)
			}
			if m.ReadAt != 0 {
				t.Fatalf("message %d read_at changed to %d", id, m.ReadAt)
			}
		}
		unread, _ := GetMessage(d, 1)
		if unread == nil || !unread.Unread {
			t.Fatalf("new unread changed: %#v", unread)
		}

		// Bot 投稿は未読でなく awaiting=0 なら一括削除の対象、未対応と未読は残る。
		n, err := DeleteReadMessagesByChannel(d, "ch")
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("deleted = %d, want 1", n)
		}
		if m, _ := GetMessage(d, 2); m != nil {
			t.Fatal("bot post was not archived")
		}
		if m, _ := GetMessage(d, 1); m == nil || m.ReadAt != 0 || !m.Unread {
			t.Fatalf("unread message was removed or changed: %#v", m)
		}
		if m, _ := GetMessage(d, 3); m == nil || !m.Awaiting || m.ReadAt != 0 {
			t.Fatalf("awaiting message was removed or changed: %#v", m)
		}

		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		d, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		again, err := GetMessage(d, 1)
		if err != nil || again == nil || again.ReadAt != 0 || !again.Unread {
			t.Fatalf("unread message after reopen = %#v, %v", again, err)
		}
		marker2, err := GetConfig(d, messagesReadAtMigrationKey)
		if err != nil || marker2 != marker {
			t.Fatalf("marker changed across reopen: %q -> %q, err=%v", marker, marker2, err)
		}
	})
}

func TestDeleteReadMessagesByChannelArchivesBotPosts(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "archive-bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ch, err := CreateChannel(d, "bots", "")
	if err != nil {
		t.Fatal(err)
	}

	plainBotID, err := AddMessage(d, Message{AuthorID: "bot", ChannelID: ch.ID, Username: "bot", Content: "plain", Components: `[]`, CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	awaitingID, err := AddMessage(d, Message{
		AuthorID: "bot", ChannelID: ch.ID, Username: "bot", Content: "question",
		Components: `[{"type":1,"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`,
		CreatedAt:  101,
	})
	if err != nil {
		t.Fatal(err)
	}
	unreadID, err := AddMessage(d, Message{TokenID: "wh", ChannelID: ch.ID, Username: "webhook", Content: "unread", CreatedAt: 102})
	if err != nil {
		t.Fatal(err)
	}

	plainBot, _ := GetMessage(d, plainBotID)
	if plainBot == nil || plainBot.Unread || plainBot.Awaiting || plainBot.ReadAt != 0 {
		t.Fatalf("plain bot message = %#v", plainBot)
	}

	n, err := DeleteReadMessagesByChannel(d, ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("deleted = %d, want 1 (plain bot post only)", n)
	}
	if m, _ := GetMessage(d, plainBotID); m != nil {
		t.Fatal("plain bot post was not archived")
	}
	if m, _ := GetMessage(d, awaitingID); m == nil || !m.Awaiting {
		t.Fatal("awaiting bot post was archived")
	}
	if m, _ := GetMessage(d, unreadID); m == nil || !m.Unread {
		t.Fatal("unread webhook message was archived")
	}
}
