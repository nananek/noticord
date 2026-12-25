package main

import (
	"context"
	"log"
	"net/http"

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
	// 既読応答は端末側の取り消し依頼の成否に左右されない(送信は best-effort)。
	notify.Sender{DB: s.db, FCM: s.fcm, Debug: s.cfg.Debug}.
		DismissChannel(context.Background(), id)
	w.WriteHeader(http.StatusNoContent)
}
