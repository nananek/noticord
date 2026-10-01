// Package misskey は Misskey の Webhook ペイロードを解釈し、noticord 内部の
// discord.Payload(embed 1件)へ変換する。これにより Misskey の Webhook URL を
// 変換用の中継サービスを挟まず、直接 "<発行したWebhook URL>/misskey" に
// 向けられる。
//
// ペイロードの形は Misskey 本体のソースで確認済み:
//   - packages/backend/src/queue/processors/UserWebhookDeliverProcessorService.ts
//     (外側: server/hookId/userId/eventId/createdAt/type/body)
//   - packages/backend/src/core/UserWebhookService.ts の UserWebhookPayload
//     (body: note|reply|renote|mention → {note}, follow|followed|unfollow → {user})
//   - packages/backend/src/core/NoteCreateService.ts (mention は本文中でメンション
//     された各ユーザー宛に body.note として配送される)
package misskey

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"noticord/internal/discord"
)

// Event は Misskey Webhook ペイロードの外側。body の形は type 依存なので
// json.RawMessage のまま保持し、ToPayload 内で型ごとにデコードする。
type Event struct {
	Server    string          `json:"server"`
	Type      string          `json:"type"`
	CreatedAt int64           `json:"createdAt"` // unix ms (Date.now())
	Body      json.RawMessage `json:"body"`
}

type user struct {
	Username  string  `json:"username"`
	Host      *string `json:"host"`
	Name      *string `json:"name"`
	AvatarURL *string `json:"avatarUrl"`
}

type note struct {
	ID        string  `json:"id"`
	Text      *string `json:"text"`
	CW        *string `json:"cw"`
	User      user    `json:"user"`
	CreatedAt string  `json:"createdAt"`
}

var noteEventLabel = map[string]string{
	"mention": "メンションされました",
	"reply":   "リプライ",
	"renote":  "Renote",
	"note":    "投稿",
}

// body.user が指す相手が follow/followed/unfollow で逆になる点に注意
// (UserFollowingService.ts で確認済み):
//   - follow:    自分がフォローした相手
//   - followed:  自分をフォローしてきた相手
//   - unfollow:  自分がフォロー解除した相手
var userEventLabel = map[string]string{
	"follow":   "フォローしました",
	"followed": "フォローされました",
	"unfollow": "フォロー解除しました",
}

// ToPayload は type に応じて body をデコードし、Discord 互換 Payload に変換する。
// 本文(Content)は空のままにし、discord.Payload.Notification の embed 要約に
// 委ねる。
func ToPayload(ev Event) (discord.Payload, error) {
	if label, ok := noteEventLabel[ev.Type]; ok {
		return notePayload(ev, label)
	}
	if label, ok := userEventLabel[ev.Type]; ok {
		return userPayload(ev, label)
	}
	return discord.Payload{}, fmt.Errorf("unsupported misskey webhook type: %s", ev.Type)
}

func notePayload(ev Event, label string) (discord.Payload, error) {
	var b struct {
		Note note `json:"note"`
	}
	if err := json.Unmarshal(ev.Body, &b); err != nil {
		return discord.Payload{}, fmt.Errorf("decode note body: %w", err)
	}
	n := b.Note

	var desc strings.Builder
	if n.CW != nil && strings.TrimSpace(*n.CW) != "" {
		desc.WriteString("**CW:** " + *n.CW)
		if n.Text != nil && strings.TrimSpace(*n.Text) != "" {
			desc.WriteString("\n" + *n.Text)
		}
	} else if n.Text != nil {
		desc.WriteString(*n.Text)
	}

	ts := n.CreatedAt
	if _, err := time.Parse(time.RFC3339, ts); err != nil {
		ts = time.UnixMilli(ev.CreatedAt).UTC().Format(time.RFC3339)
	}

	return discord.Payload{
		Username: "Misskey",
		Embeds: []discord.Embed{{
			Author:      authorOf(ev.Server, n.User),
			Title:       label,
			Description: desc.String(),
			URL:         strings.TrimSuffix(ev.Server, "/") + "/notes/" + n.ID,
			Timestamp:   ts,
		}},
	}, nil
}

func userPayload(ev Event, label string) (discord.Payload, error) {
	var b struct {
		User user `json:"user"`
	}
	if err := json.Unmarshal(ev.Body, &b); err != nil {
		return discord.Payload{}, fmt.Errorf("decode user body: %w", err)
	}

	return discord.Payload{
		Username: "Misskey",
		Embeds: []discord.Embed{{
			Author: authorOf(ev.Server, b.User),
			Title:  label,
			URL:    profileURL(ev.Server, b.User),
		}},
	}, nil
}

func authorOf(server string, u user) *discord.EmbedAuthor {
	name := u.Username
	if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
		name = *u.Name
	}
	handle := "@" + u.Username
	if u.Host != nil && *u.Host != "" {
		handle += "@" + *u.Host
	}
	a := &discord.EmbedAuthor{
		Name: name + " (" + handle + ")",
		URL:  profileURL(server, u),
	}
	if u.AvatarURL != nil {
		a.IconURL = *u.AvatarURL
	}
	return a
}

func profileURL(server string, u user) string {
	handle := u.Username
	if u.Host != nil && *u.Host != "" {
		handle += "@" + *u.Host
	}
	return strings.TrimSuffix(server, "/") + "/@" + handle
}
