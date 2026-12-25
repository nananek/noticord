// Package gateway は Discord 互換 Gateway(WebSocket)と、Discord API v10 の
// オブジェクト組み立てを担当する。
package gateway

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"noticord/internal/db"
)

// Objects は DB の既存データを Discord API v10 の形へ変換する。
type Objects struct {
	DB       *sql.DB
	BaseURL  string
	Identity db.BotIdentity
	// BotID / BotName は API を呼んでいる Bot の ID と表示名。
	// 未指定なら既定の Bot(application ID と "noticord")を使う。
	BotID   string
	BotName string
}

// NewObjects は既定の Bot を対象にした変換器を返す。
func NewObjects(d *sql.DB, baseURL string) (*Objects, error) {
	id, err := db.LoadBotIdentity(d)
	if err != nil {
		return nil, err
	}
	bot, err := db.GetDefaultBot(d)
	if err != nil {
		return nil, err
	}
	o := &Objects{DB: d, BaseURL: baseURL, Identity: id, BotID: id.ApplicationID, BotName: "noticord"}
	if bot != nil {
		o.BotID = bot.ID
		o.Identity.ApplicationID = bot.ID
		o.Identity.BotUserID = bot.ID
		if bot.Name != "" {
			o.BotName = bot.Name
		}
	}
	return o, nil
}

// NewObjectsForBot は指定した Bot を対象にした変換器を返す。
// application ID と bot user ID はその Bot の ID になる。
func NewObjectsForBot(d *sql.DB, baseURL string, bot *db.Bot) (*Objects, error) {
	id, err := db.LoadBotIdentity(d)
	if err != nil {
		return nil, err
	}
	if bot != nil {
		id.ApplicationID = bot.ID
		id.BotUserID = bot.ID
	}
	o := &Objects{DB: d, BaseURL: baseURL, Identity: id, BotID: id.ApplicationID, BotName: "noticord"}
	if bot != nil && bot.Name != "" {
		o.BotName = bot.Name
	}
	return o, nil
}

func (o *Objects) botName() string {
	if o.BotName != "" {
		return o.BotName
	}
	return "noticord"
}

// UserObject は任意のユーザーを Discord の user オブジェクトにする。
func (o *Objects) UserObject(id, username string) map[string]any {
	if username == "" {
		username = "admin"
	}
	return map[string]any{
		"id":                     id,
		"username":               username,
		"global_name":            username,
		"discriminator":          "0",
		"avatar":                 nil,
		"bot":                    false,
		"system":                 false,
		"mfa_enabled":            false,
		"banner":                 nil,
		"accent_color":           nil,
		"locale":                 "en-US",
		"verified":               true,
		"email":                  nil,
		"flags":                  0,
		"premium_type":           0,
		"public_flags":           0,
		"avatar_decoration_data": nil,
	}
}

// BotUser は Bot 自身の user オブジェクトを返す。
func (o *Objects) BotUser() map[string]any {
	u := o.UserObject(o.Identity.BotUserID, o.botName())
	u["bot"] = true
	u["mfa_enabled"] = true
	return u
}

// Application は GET /oauth2/applications/@me のオブジェクトを返す。
func (o *Objects) Application() map[string]any {
	return map[string]any{
		"id":                             o.Identity.ApplicationID,
		"name":                           o.botName(),
		"icon":                           nil,
		"description":                    "noticord Discord-compatible bot",
		"rpc_origins":                    []string{},
		"bot_public":                     true,
		"bot_require_code_grant":         false,
		"owner":                          o.UserObject(o.Identity.OwnerID, "admin"),
		"verify_key":                     "",
		"team":                           nil,
		"guild_id":                       o.Identity.GuildID,
		"slash_commands":                 []any{},
		"flags":                          0,
		"approximate_guild_count":        1,
		"approximate_user_install_count": 0,
	}
}

func (o *Objects) fixedRole() map[string]any {
	// 単一ユーザー運用のため、@everyone に管理者ビットを与えた固定ロールだけ返す。
	return map[string]any{
		"id":          o.Identity.GuildID,
		"name":        "@everyone",
		"permissions": "8",
		"position":    0,
		"color":       0,
		"hoist":       false,
		"managed":     false,
		"mentionable": false,
		"flags":       0,
	}
}

// GuildChannels は noticord のグループをカテゴリ(type 4)、チャンネルを
// テキストチャンネル(type 0)として返す。DM 用チャンネルは除外する。
func (o *Objects) GuildChannels() ([]map[string]any, error) {
	groups, err := db.ListGroups(o.DB)
	if err != nil {
		return nil, err
	}
	channels, err := db.ListChannels(o.DB)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(groups)+len(channels))
	for _, g := range groups {
		out = append(out, map[string]any{
			"id":                    g.ID,
			"type":                  4,
			"guild_id":              o.Identity.GuildID,
			"position":              g.Position,
			"permission_overwrites": []any{},
			"name":                  g.Name,
			"flags":                 0,
		})
	}
	for _, c := range channels {
		if c.ID == o.Identity.DMChannelID {
			continue
		}
		out = append(out, o.ChannelObject(c))
	}
	return out, nil
}

// ChannelObject は noticord チャンネルを Discord のテキストチャンネルにする。
func (o *Objects) ChannelObject(c db.Channel) map[string]any {
	var parentID any
	if c.GroupID != "" {
		parentID = c.GroupID
	}
	return map[string]any{
		"id":                    c.ID,
		"type":                  0,
		"guild_id":              o.Identity.GuildID,
		"position":              c.Position,
		"permission_overwrites": []any{},
		"name":                  c.Name,
		"topic":                 c.Topic,
		"nsfw":                  false,
		"last_message_id":       nil,
		"parent_id":             parentID,
		"rate_limit_per_user":   0,
		"flags":                 0,
	}
}

// DMChannelObject は DM チャンネル(type 1)を返す。
func (o *Objects) DMChannelObject(c db.Channel) map[string]any {
	return map[string]any{
		"id":              c.ID,
		"type":            1,
		"last_message_id": nil,
		"recipients":      []any{o.UserObject(o.Identity.OwnerID, "admin")},
		"flags":           0,
	}
}

// CategoryObject はチャンネルグループをカテゴリ(type 4)にする。
func (o *Objects) CategoryObject(g db.Group) map[string]any {
	return map[string]any{
		"id":                    g.ID,
		"type":                  4,
		"guild_id":              o.Identity.GuildID,
		"position":              g.Position,
		"permission_overwrites": []any{},
		"name":                  g.Name,
		"flags":                 0,
	}
}

// Guild は固定 guild 1 つのオブジェクトを返す。withChannels が true なら
// GUILD_CREATE 用に channels と members を含める。
func (o *Objects) Guild(withChannels bool) (map[string]any, error) {
	g := map[string]any{
		"id":                            o.Identity.GuildID,
		"name":                          "noticord",
		"icon":                          nil,
		"splash":                        nil,
		"discovery_splash":              nil,
		"owner_id":                      o.Identity.OwnerID,
		"afk_channel_id":                nil,
		"afk_timeout":                   300,
		"widget_enabled":                false,
		"verification_level":            0,
		"default_message_notifications": 0,
		"explicit_content_filter":       0,
		"roles":                         []any{o.fixedRole()},
		"emojis":                        []any{},
		"features":                      []string{},
		"mfa_level":                     0,
		"application_id":                o.Identity.ApplicationID,
		"system_channel_id":             nil,
		"system_channel_flags":          0,
		"rules_channel_id":              nil,
		"vanity_url_code":               nil,
		"description":                   nil,
		"banner":                        nil,
		"premium_tier":                  0,
		"premium_subscription_count":    0,
		"preferred_locale":              "en-US",
		"public_updates_channel_id":     nil,
		"nsfw_level":                    0,
		"stickers":                      []any{},
		"premium_progress_bar_enabled":  false,
		"unavailable":                   false,
	}
	if withChannels {
		chs, err := o.GuildChannels()
		if err != nil {
			return nil, err
		}
		g["channels"] = chs
		joined := time.Now().UTC().Format(time.RFC3339)
		g["members"] = []any{
			map[string]any{
				"user":          o.BotUser(),
				"nick":          nil,
				"roles":         []string{},
				"joined_at":     joined,
				"deaf":          false,
				"mute":          false,
				"pending":       false,
				"flags":         0,
				"avatar":        nil,
				"premium_since": nil,
			},
			map[string]any{
				"user":          o.UserObject(o.Identity.OwnerID, "admin"),
				"nick":          nil,
				"roles":         []string{},
				"joined_at":     joined,
				"deaf":          false,
				"mute":          false,
				"pending":       false,
				"flags":         0,
				"avatar":        nil,
				"premium_since": nil,
			},
		}
		g["member_count"] = 2
	}
	return g, nil
}

func rawJSONArray(s string) json.RawMessage {
	if s == "" {
		return json.RawMessage("[]")
	}
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(s), &arr); err != nil {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(arr)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

// MessageObject は DB のメッセージを Discord の message オブジェクトにする。
func (o *Objects) MessageObject(m *db.Message) map[string]any {
	authorID := m.AuthorID
	author := map[string]any(nil)
	if authorID != "" {
		// Bot が投稿したメッセージ。削除後も表示名が残るよう、メッセージ側の
		// username をそのまま使う(既定の Bot は "noticord")。
		name := m.Username
		if name == "" {
			name = "noticord"
		}
		u := o.UserObject(authorID, name)
		u["bot"] = true
		author = u
	} else {
		id := m.TokenID
		if id == "" {
			id = "0"
		}
		name := m.Username
		if name == "" {
			name = "noticord"
		}
		author = map[string]any{
			"id":            id,
			"username":      name,
			"discriminator": "0000",
			"avatar":        nil,
			"bot":           true,
			"public_flags":  0,
		}
	}

	attachments := make([]map[string]any, 0, len(m.Attachments))
	for _, a := range m.Attachments {
		url := ""
		if o.BaseURL != "" {
			url = o.BaseURL + "/api/attachments/" + strconv.FormatInt(a.ID, 10)
		}
		attachments = append(attachments, map[string]any{
			"id":           a.PublicID,
			"filename":     a.Filename,
			"description":  a.Description,
			"content_type": a.ContentType,
			"size":         a.Size,
			"url":          url,
			"proxy_url":    url,
			"height":       nil,
			"width":        nil,
			"ephemeral":    false,
		})
	}

	var edited any
	if m.EditedAt > 0 {
		edited = time.Unix(m.EditedAt, 0).UTC().Format(time.RFC3339)
	}
	msgID := m.Snowflake
	if msgID == "" {
		msgID = strconv.FormatInt(m.ID, 10)
	}
	guildID := o.Identity.GuildID
	if m.ChannelID == o.Identity.DMChannelID {
		guildID = ""
	}
	obj := map[string]any{
		"id":               msgID,
		"type":             0,
		"content":          m.Content,
		"channel_id":       m.ChannelID,
		"author":           author,
		"attachments":      attachments,
		"embeds":           rawJSONArray(m.Embeds),
		"mentions":         []any{},
		"mention_roles":    []string{},
		"pinned":           false,
		"mention_everyone": false,
		"tts":              false,
		"timestamp":        time.Unix(m.CreatedAt, 0).UTC().Format(time.RFC3339),
		"edited_timestamp": edited,
		"flags":            0,
		"components":       rawJSONArray(m.Components),
	}
	if guildID != "" {
		obj["guild_id"] = guildID
	}
	if m.TokenID != "" {
		obj["webhook_id"] = m.TokenID
	}
	if m.AuthorID != "" {
		// application ID は投稿した Bot の ID(従来の規約と同じ)。
		obj["application_id"] = m.AuthorID
	}
	return obj
}

// InteractionMessage は interaction 対象メッセージを含む INTERACTION_CREATE 用の
// ペイロードを組み立てる。
func (o *Objects) InteractionPayload(i db.Interaction, token string, msg *db.Message) map[string]any {
	componentType := i.ComponentType
	if componentType == 0 {
		componentType = 2
	}
	data := map[string]any{
		"custom_id":      i.CustomID,
		"component_type": componentType,
	}
	if componentType == 3 {
		values := []string{}
		if i.Values != "" {
			_ = json.Unmarshal([]byte(i.Values), &values)
		}
		if values == nil {
			values = []string{}
		}
		data["values"] = values
	}
	payload := map[string]any{
		"id":             i.ID,
		"application_id": i.ApplicationID,
		"type":           3, // MESSAGE_COMPONENT
		"data":           data,
		"guild_id":       i.GuildID,
		"channel_id":     i.ChannelID,
		"member": map[string]any{
			"user":        o.UserObject(i.UserID, "admin"),
			"roles":       []string{},
			"permissions": "8",
			"joined_at":   time.Unix(i.CreatedAt, 0).UTC().Format(time.RFC3339),
			"deaf":        false,
			"mute":        false,
			"flags":       0,
		},
		"token":           token,
		"version":         1,
		"app_permissions": "8",
		"locale":          "en-US",
		"entitlements":    []any{},
	}
	if msg != nil {
		payload["message"] = o.MessageObject(msg)
	}
	return payload
}

// ModalSubmitPayload はモーダル送信（type 5: MODAL_SUBMIT）の
// INTERACTION_CREATE ペイロードを作る。data にはモーダルの custom_id と、
// 送信された値で埋めた components が入る。
func (o *Objects) ModalSubmitPayload(i db.Interaction, token string, msg *db.Message, components []any) map[string]any {
	payload := o.InteractionPayload(i, token, msg)
	payload["type"] = 5 // MODAL_SUBMIT
	payload["data"] = map[string]any{
		"custom_id":  i.CustomID,
		"components": components,
	}
	return payload
}
