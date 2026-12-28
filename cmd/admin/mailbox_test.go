package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"noticord/internal/broker"
	"noticord/internal/db"
)

func TestMarkMessageReadPublishesEventAndIsIdempotent(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	bkr := broker.New()
	s := &server{db: d, cfg: cfg, broker: bkr}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	mid, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "alert", CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	events, cancel := bkr.Subscribe()
	defer cancel()

	unauth := doJSON(t, mux, http.MethodPost, "/api/messages/1/read", nil)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated read: status = %d", unauth.Code)
	}
	missing := doJSON(t, mux, http.MethodPost, "/api/messages/999/read", nil, cookie)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing message: status = %d", missing.Code)
	}

	now := time.Unix(123456, 0)
	s.clock = func() time.Time { return now }
	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mid, 10)+"/read", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("mark read: status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !decodeJSONMap(t, rec)["ok"].(bool) {
		t.Fatalf("mark read body = %s", rec.Body.String())
	}
	select {
	case ev := <-events:
		if ev.Type != "read" || ev.ChannelID != ch.ID {
			t.Fatalf("event = %+v", ev)
		}
		data, _ := ev.Data.(map[string]any)
		if data["id"] != strconv.FormatInt(mid, 10) {
			t.Fatalf("event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("read event was not published")
	}
	m, _ := db.GetMessage(d, mid)
	if m.ReadAt != 123456 || m.Unread {
		t.Fatalf("message after read = %+v", m)
	}

	now = time.Unix(999999, 0)
	rec2 := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mid, 10)+"/read", nil, cookie)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second read: status = %d", rec2.Code)
	}
	m, _ = db.GetMessage(d, mid)
	if m.ReadAt != 123456 {
		t.Fatalf("second read changed read_at to %d", m.ReadAt)
	}
}

func TestMarkChannelReadMarksMessagesAndPublishes(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	bkr := broker.New()
	s := &server{db: d, cfg: cfg, broker: bkr}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	mid, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "alert", CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	events, cancel := bkr.Subscribe()
	defer cancel()
	rec := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/read", nil, cookie)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("mark channel read: status = %d body=%s", rec.Code, rec.Body.String())
	}
	select {
	case ev := <-events:
		if ev.Type != "read" || ev.ChannelID != ch.ID {
			t.Fatalf("event = %+v", ev)
		}
		data, _ := ev.Data.(map[string]any)
		if data["all"] != true {
			t.Fatalf("event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("channel read event was not published")
	}
	m, _ := db.GetMessage(d, mid)
	if m.ReadAt == 0 || m.Unread {
		t.Fatalf("message after channel read = %+v", m)
	}
	cs, _ := db.ListChannels(d)
	for _, c := range cs {
		if c.ID == ch.ID && c.UnreadCount != 0 {
			t.Fatalf("channel after read = %+v", c)
		}
	}
}

func TestDismissChannelKeepsMessagesUnread(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	sender, capt := newTestFCMSender(t)
	s := &server{db: d, cfg: cfg, fcm: sender}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	mid, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "alert", CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	registerFCMToken(t, d, "device-1", "fcm-token-1")
	if err := db.UpsertActiveNotification(d, "device-1", ch.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	unauth := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/dismiss", nil)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated dismiss: status = %d", unauth.Code)
	}
	missing := doJSON(t, mux, http.MethodPost, "/api/channels/missing/dismiss", nil, cookie)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing channel dismiss: status = %d", missing.Code)
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/dismiss", nil, cookie)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss: status = %d body=%s", rec.Code, rec.Body.String())
	}
	active, err := db.ListActiveNotificationTokens(d, ch.ID)
	if err != nil || len(active) != 0 {
		t.Fatalf("active notifications after dismiss = %+v err=%v", active, err)
	}
	if len(capt.all()) != 1 {
		t.Fatalf("dismiss fcm sends = %d, want 1", len(capt.all()))
	}
	m, err := db.GetMessage(d, mid)
	if err != nil || m == nil {
		t.Fatalf("get message: %v", err)
	}
	if m.ReadAt != 0 || !m.Unread {
		t.Fatalf("dismiss must not mark messages read: %+v", m)
	}
}

func TestChannelListAndMessagesIncludeMailboxFields(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	s := &server{db: d, cfg: cfg}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "unread", CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.AddMessage(d, db.Message{AuthorID: "bot", ChannelID: ch.ID, Username: "bot", Content: "question",
		Components: `[{"type":1,"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`, CreatedAt: 101})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	rec := doJSON(t, mux, http.MethodGet, "/api/channels", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list channels: %d %s", rec.Code, rec.Body.String())
	}
	var chs []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &chs); err != nil {
		t.Fatal(err)
	}
	foundChannel := false
	for _, c := range chs {
		if c["id"] == ch.ID {
			foundChannel = true
			if c["unread_count"].(float64) != 1 || c["awaiting_count"].(float64) != 1 {
				t.Fatalf("channel counts = %#v", c)
			}
		}
	}
	if !foundChannel {
		t.Fatalf("channel not found in %#v", chs)
	}
	rec = doJSON(t, mux, http.MethodGet, "/api/channels/"+ch.ID+"/messages?limit=500", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list messages: %d %s", rec.Code, rec.Body.String())
	}
	var ms []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ms); err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 {
		t.Fatalf("messages = %#v", ms)
	}
	foundUnread, foundAwaiting := false, false
	for _, m := range ms {
		if m["unread"] == true && m["awaiting"] == false && m["read_at"].(float64) == 0 {
			foundUnread = true
		}
		if m["awaiting"] == true && m["unread"] == false && m["read_at"].(float64) == 0 {
			foundAwaiting = true
		}
	}
	if !foundUnread || !foundAwaiting {
		t.Fatalf("messages missing fields: %#v", ms)
	}
}

func TestBotMessageAwaitingEventsOnCreateAndEdit(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	bkr := broker.New()
	s := &server{db: d, cfg: cfg, broker: bkr}
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := bkr.Subscribe()
	defer cancel()
	components := `[{"type":1,"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`
	m, err := s.createBotMessage(nil, ch.ID, "question", "[]", components, "{}")
	if err != nil {
		t.Fatal(err)
	}
	if !m.Awaiting || m.Unread {
		t.Fatalf("created bot message = %+v", m)
	}
	select {
	case ev := <-events:
		if ev.Type != "message" {
			t.Fatalf("event = %+v", ev)
		}
		em, ok := ev.Data.(db.Message)
		if !ok || !em.Awaiting || em.Unread {
			t.Fatalf("message event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("message event not published")
	}
	if _, err := s.updateMessageFields(m, "answered", "[]", components, "{}"); err != nil {
		t.Fatal(err)
	}
	if m.Awaiting {
		t.Fatal("edited message must clear awaiting in memory")
	}
	select {
	case ev := <-events:
		if ev.Type != "update" {
			t.Fatalf("event = %+v", ev)
		}
		em, ok := ev.Data.(db.Message)
		if !ok || em.Awaiting {
			t.Fatalf("update event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("update event not published")
	}
	got, _ := db.GetMessage(d, m.ID)
	if got.Awaiting {
		t.Fatalf("stored message still awaiting: %+v", got)
	}
}

func TestMarkMessageUnreadAPI(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	bkr := broker.New()
	s := &server{db: d, cfg: cfg, broker: bkr}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	mid, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "alert", ReadAt: 100, CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	events, cancel := bkr.Subscribe()
	defer cancel()

	if rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mid, 10)+"/unread", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated unread: status = %d", rec.Code)
	}
	if rec := doJSON(t, mux, http.MethodPost, "/api/messages/abc/unread", nil, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id unread: status = %d", rec.Code)
	}
	if rec := doJSON(t, mux, http.MethodPost, "/api/messages/999/unread", nil, cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("missing message unread: status = %d", rec.Code)
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mid, 10)+"/unread", nil, cookie)
	if rec.Code != http.StatusOK || !decodeJSONMap(t, rec)["ok"].(bool) {
		t.Fatalf("unread: status = %d body=%s", rec.Code, rec.Body.String())
	}
	select {
	case ev := <-events:
		if ev.Type != "read" || ev.ChannelID != ch.ID {
			t.Fatalf("event = %+v", ev)
		}
		data, _ := ev.Data.(map[string]any)
		if data["id"] != strconv.FormatInt(mid, 10) || data["unread"] != true {
			t.Fatalf("event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("unread event was not published")
	}
	m, _ := db.GetMessage(d, mid)
	if m.ReadAt != 0 || !m.Unread {
		t.Fatalf("message after unread = %+v", m)
	}
	rec2 := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mid, 10)+"/unread", nil, cookie)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second unread: status = %d", rec2.Code)
	}
	select {
	case ev := <-events:
		if ev.Type != "read" {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("second unread event was not published")
	}
	m, _ = db.GetMessage(d, mid)
	if m.ReadAt != 0 || !m.Unread {
		t.Fatalf("message after second unread = %+v", m)
	}
}

func TestMarkMessageReadEventHasUnreadFalse(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	bkr := broker.New()
	s := &server{db: d, cfg: cfg, broker: bkr}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	mid, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Username: "grafana", Content: "alert", CreatedAt: 100})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	events, cancel := bkr.Subscribe()
	defer cancel()
	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mid, 10)+"/read", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("mark read: status = %d body=%s", rec.Code, rec.Body.String())
	}
	select {
	case ev := <-events:
		data, _ := ev.Data.(map[string]any)
		if data["unread"] != false {
			t.Fatalf("read event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("read event was not published")
	}
}

func TestArchiveChannelReadAPI(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	bkr := broker.New()
	s := &server{db: d, cfg: cfg, broker: bkr}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateChannel(d, "other", "")
	if err != nil {
		t.Fatal(err)
	}
	readID, _, err := db.AddMessageWithAttachments(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Content: "read", ReadAt: 100, CreatedAt: 100}, []db.Attachment{
		{Filename: "a.png", ContentType: "image/png", Size: 1, Data: []byte{1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unreadID, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Content: "unread", CreatedAt: 101})
	if err != nil {
		t.Fatal(err)
	}
	awaitingID, err := db.AddMessage(d, db.Message{AuthorID: "bot", ChannelID: ch.ID, Content: "ask",
		Components: `[{"type":1,"components":[{"type":2,"custom_id":"ok","label":"OK"}]}]`, ReadAt: 100, CreatedAt: 102})
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: other.ID, Content: "other", ReadAt: 100, CreatedAt: 103})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	events, cancel := bkr.Subscribe()
	defer cancel()

	if rec := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/archive", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated archive: status = %d", rec.Code)
	}
	if rec := doJSON(t, mux, http.MethodPost, "/api/channels/missing/archive", nil, cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("missing channel archive: status = %d", rec.Code)
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/channels/"+ch.ID+"/archive", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive: status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := decodeJSONMap(t, rec)["deleted"].(float64); got != 1 {
		t.Fatalf("archive deleted = %v body=%s", got, rec.Body.String())
	}
	select {
	case ev := <-events:
		if ev.Type != "delete" || ev.ChannelID != ch.ID {
			t.Fatalf("event = %+v", ev)
		}
		data, _ := ev.Data.(map[string]any)
		if data["bulk"] != true {
			t.Fatalf("event data = %#v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("bulk delete event was not published")
	}
	if m, _ := db.GetMessage(d, readID); m != nil {
		t.Fatal("read message survived archive")
	}
	if m, _ := db.GetMessage(d, unreadID); m == nil {
		t.Fatal("unread message was deleted")
	}
	if m, _ := db.GetMessage(d, awaitingID); m == nil {
		t.Fatal("awaiting message was deleted")
	}
	if m, _ := db.GetMessage(d, otherID); m == nil {
		t.Fatal("other channel message was deleted")
	}
	var attachments int
	if err := d.QueryRow("SELECT COUNT(*) FROM attachments WHERE message_id=?", readID).Scan(&attachments); err != nil {
		t.Fatal(err)
	}
	if attachments != 0 {
		t.Fatalf("attachments not cascaded: %d", attachments)
	}
}

func TestListChannelMessagesAttachmentsOrderAndEmpty(t *testing.T) {
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	s := &server{db: d, cfg: cfg}
	mux := s.routes(http.NotFoundHandler())
	ch, err := db.CreateChannel(d, "alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = db.AddMessageWithAttachments(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Content: "with", CreatedAt: 100}, []db.Attachment{
		{Filename: "first.png", ContentType: "image/png", Size: 1, Data: []byte{1}},
		{Filename: "second.png", ContentType: "image/png", Size: 1, Data: []byte{2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.AddMessage(d, db.Message{TokenID: "wh", ChannelID: ch.ID, Content: "without", CreatedAt: 200})
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := createTestSession(t, d)
	rec := doJSON(t, mux, http.MethodGet, "/api/channels/"+ch.ID+"/messages?limit=500", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list messages: %d %s", rec.Code, rec.Body.String())
	}
	var ms []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ms); err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 {
		t.Fatalf("messages = %d", len(ms))
	}
	for _, m := range ms {
		rawAttachments, present := m["attachments"]
		switch m["content"] {
		case "with":
			as, ok := rawAttachments.([]any)
			if !ok || len(as) != 2 || as[0].(map[string]any)["filename"] != "first.png" || as[1].(map[string]any)["filename"] != "second.png" {
				t.Fatalf("attachments = %#v", rawAttachments)
			}
		case "without":
			if !present {
				continue
			}
			as, ok := rawAttachments.([]any)
			if !ok || len(as) != 0 {
				t.Fatalf("empty attachments = %#v", rawAttachments)
			}
		default:
			t.Fatalf("unexpected message = %#v", m)
		}
	}
}
