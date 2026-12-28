package main

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"noticord/internal/broker"
	"noticord/internal/db"
	"noticord/internal/notify"
)

// markChannelRead は POST /api/channels/{id}/read。チャンネルを開いて既読に
// したとき、そのチャンネルの表示中の FCM 通知を取り消すよう各端末へ依頼し、
// サーバー側の通知管理から外す。Web Push 側は開いている PWA が同じ tag の
// 通知を閉じる。
func (s *server) markChannelRead(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := db.GetChannel(s.db, id)
	if err != nil {
		log.Printf("get channel for read: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if ch == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "channel not found"})
		return
	}
	if err := db.MarkChannelMessagesRead(s.db, id, s.now().Unix()); err != nil {
		log.Printf("mark channel messages read: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "read", ChannelID: id, Data: map[string]any{"all": true}})
	}
	s.dismissChannelNotifications(id)
	w.WriteHeader(http.StatusNoContent)
}

// dismissChannel は POST /api/channels/{id}/dismiss。メッセージの既読状態は
// 変えずに、そのチャンネルの表示中の通知だけを取り消す(チャンネルを開いた時用)。
func (s *server) dismissChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := db.GetChannel(s.db, id)
	if err != nil {
		log.Printf("get channel for dismiss: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if ch == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "channel not found"})
		return
	}
	s.dismissChannelNotifications(id)
	w.WriteHeader(http.StatusNoContent)
}

// markMessageRead は POST /api/messages/{id}/read。未読なら既読にし、
// 開いている画面へ read イベントを配信する(既読済みでも冪等)。
func (s *server) markMessageRead(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad id"})
		return
	}
	m, err := db.GetMessage(s.db, id)
	if err != nil {
		log.Printf("get message for read: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if m == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "message not found"})
		return
	}
	if err := db.MarkMessageRead(s.db, id, s.now().Unix()); err != nil {
		log.Printf("mark message read: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "read", ChannelID: m.ChannelID, Data: map[string]any{
			"id":     strconv.FormatInt(id, 10),
			"unread": false,
		}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// markMessageUnread は POST /api/messages/{id}/unread。既読状態を未読へ戻し、
// 開いている画面へ read(unread=true) イベントを配信する(未読でも冪等)。
func (s *server) markMessageUnread(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad id"})
		return
	}
	m, err := db.GetMessage(s.db, id)
	if err != nil {
		log.Printf("get message for unread: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if m == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "message not found"})
		return
	}
	if err := db.MarkMessageUnread(s.db, id); err != nil {
		log.Printf("mark message unread: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "read", ChannelID: m.ChannelID, Data: map[string]any{
			"id":     strconv.FormatInt(id, 10),
			"unread": true,
		}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// archiveChannelRead は POST /api/channels/{id}/archive。そのチャンネルの
// 既読かつ未対応でないメッセージだけを物理削除し、開いている画面へ一括削除を通知する。
func (s *server) archiveChannelRead(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := db.GetChannel(s.db, id)
	if err != nil {
		log.Printf("get channel for archive: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if ch == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "channel not found"})
		return
	}
	deleted, err := db.DeleteReadMessagesByChannel(s.db, id)
	if err != nil {
		log.Printf("archive channel read: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "delete", ChannelID: id, Data: map[string]any{"bulk": true}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

// dismissChannelNotifications は表示中の FCM 通知を取り消すよう端末へ依頼する。
// 応答は取り消し依頼の成否に左右されない(送信は best-effort)。
func (s *server) dismissChannelNotifications(id string) {
	notify.Sender{DB: s.db, FCM: s.fcm, Debug: s.cfg.Debug}.
		DismissChannel(context.Background(), id)
}
