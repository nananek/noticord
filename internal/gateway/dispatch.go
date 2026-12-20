package gateway

import (
	"strconv"

	"noticord/internal/db"
)

// DispatchMessageCreate は MESSAGE_CREATE を Gateway へ配送する。
func (h *Hub) DispatchMessageCreate(m *db.Message) {
	if m == nil {
		return
	}
	h.Dispatch("MESSAGE_CREATE", h.objects.MessageObject(m))
}

// DispatchMessageUpdate は MESSAGE_UPDATE を Gateway へ配送する。
func (h *Hub) DispatchMessageUpdate(m *db.Message) {
	if m == nil {
		return
	}
	h.Dispatch("MESSAGE_UPDATE", h.objects.MessageObject(m))
}

// DispatchMessageDelete は MESSAGE_DELETE を Gateway へ配送する。
func (h *Hub) DispatchMessageDelete(m *db.Message) {
	if m == nil {
		return
	}
	id := m.Snowflake
	if id == "" {
		id = strconv.FormatInt(m.ID, 10)
	}
	payload := map[string]any{
		"id":         id,
		"channel_id": m.ChannelID,
	}
	if h.objects.Identity.GuildID != "" && m.ChannelID != h.objects.Identity.DMChannelID {
		payload["guild_id"] = h.objects.Identity.GuildID
	}
	h.Dispatch("MESSAGE_DELETE", payload)
}
