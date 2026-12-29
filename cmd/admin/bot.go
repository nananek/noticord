package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noticord/internal/broker"
	"noticord/internal/db"
	"noticord/internal/discord"
	"noticord/internal/gateway"
	"noticord/internal/notify"
	"noticord/internal/push"
	"noticord/internal/snowflake"
)

const (
	botPrefix        = "/api/v10/"
	maxBotBody       = 1 << 20 // 1 MiB
	interactionTTL   = 15 * time.Minute
	maxContentLength = 2000
)

// ---- 管理者向け Bot 設定 API ----

func (s *server) baseURL(r *http.Request) string {
	if s.cfg.Origin != "" {
		return s.cfg.Origin
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if r.Host == "" {
		return ""
	}
	return scheme + "://" + r.Host
}

func (s *server) websocketURL(r *http.Request) string {
	base := s.baseURL(r)
	switch {
	case strings.HasPrefix(base, "https://"):
		base = "wss://" + strings.TrimPrefix(base, "https://")
	case strings.HasPrefix(base, "http://"):
		base = "ws://" + strings.TrimPrefix(base, "http://")
	}
	return strings.TrimRight(base, "/") + "/gateway"
}

func (s *server) botInfo(r *http.Request) (map[string]any, error) {
	id, err := db.LoadBotIdentity(s.db)
	if err != nil {
		return nil, err
	}
	bot, err := db.GetDefaultBot(s.db)
	if err != nil {
		return nil, err
	}
	appID := id.ApplicationID
	name := "noticord"
	hash := ""
	var issued int64
	if bot != nil {
		appID = bot.ID
		if bot.Name != "" {
			name = bot.Name
		}
		hash = bot.TokenHash
		issued = bot.TokenIssuedAt
	}
	return map[string]any{
		"base_url":        s.baseURL(r),
		"application_id":  appID,
		"bot_user_id":     appID,
		"bot_name":        name,
		"guild_id":        id.GuildID,
		"gateway_url":     s.websocketURL(r),
		"has_token":       hash != "",
		"token_issued_at": issued,
	}, nil
}

func (s *server) getBotInfo(w http.ResponseWriter, r *http.Request) {
	info, err := s.botInfo(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *server) issueBotToken(w http.ResponseWriter, r *http.Request) {
	token := randToken()
	now := s.now().Unix()
	if err := db.SetBotTokenHash(s.db, hashToken(token), now); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if bot, _ := db.GetDefaultBot(s.db); bot != nil {
		if h := s.botHub(); h != nil {
			h.DisconnectBot(bot.ID)
		}
	}
	info, err := s.botInfo(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// 平文トークンは発行時のこの応答にだけ含める(DB にはハッシュのみ保存)。
	info["token"] = token
	writeJSON(w, http.StatusOK, info)
}

func (s *server) revokeBotToken(w http.ResponseWriter, r *http.Request) {
	bot, _ := db.GetDefaultBot(s.db)
	if err := db.ClearBotToken(s.db); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if h := s.botHub(); h != nil && bot != nil {
		h.DisconnectBot(bot.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- 管理 API: 複数 Bot ----

const maxBotNameLen = 100

func botView(b *db.Bot) map[string]any {
	return map[string]any{
		"id":              b.ID,
		"name":            b.Name,
		"is_default":      b.IsDefault,
		"has_token":       b.TokenHash != "",
		"token_issued_at": b.TokenIssuedAt,
		"created_at":      b.CreatedAt,
	}
}

func validateBotName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "name_required"
	}
	if utf8.RuneCountInString(name) > maxBotNameLen {
		return "", "name_too_long"
	}
	return name, ""
}

func (s *server) listBots(w http.ResponseWriter, r *http.Request) {
	bots, err := db.ListBots(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	out := make([]map[string]any, 0, len(bots))
	for i := range bots {
		out = append(out, botView(&bots[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createBot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	name, code := validateBotName(body.Name)
	if code != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": code})
		return
	}
	now := s.now().Unix()
	token := randToken()
	bot, err := db.CreateBot(s.db, name, hashToken(token), now, now)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	view := botView(bot)
	// 平文トークンは作成時のこの応答にだけ含める。
	view["token"] = token
	writeJSON(w, http.StatusOK, view)
}

func (s *server) renameBot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	bot, err := db.GetBot(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if bot == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "bot_not_found"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	name, code := validateBotName(body.Name)
	if code != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": code})
		return
	}
	if err := db.RenameBot(s.db, id, name); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	bot, err = db.GetBot(s.db, id)
	if err != nil || bot == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "bot_reload_failed"})
		return
	}
	writeJSON(w, http.StatusOK, botView(bot))
}

func (s *server) issueBotTokenFor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	bot, err := db.GetBot(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if bot == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "bot_not_found"})
		return
	}
	token := randToken()
	now := s.now().Unix()
	if err := db.SetBotTokenHashByID(s.db, id, hashToken(token), now); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if h := s.botHub(); h != nil {
		h.DisconnectBot(id)
	}
	bot, err = db.GetBot(s.db, id)
	if err != nil || bot == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "bot_reload_failed"})
		return
	}
	view := botView(bot)
	// 平文トークンは再発行時のこの応答にだけ含める。
	view["token"] = token
	writeJSON(w, http.StatusOK, view)
}

func (s *server) deleteBot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	bot, err := db.GetBot(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if bot == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "bot_not_found"})
		return
	}
	if err := db.DeleteBot(s.db, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if h := s.botHub(); h != nil {
		h.DisconnectBot(id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Bot API 認証 ----

func botAuthToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) < 4 || !strings.EqualFold(h[:4], "Bot ") {
		return ""
	}
	return strings.TrimSpace(h[4:])
}

type botCtxKey struct{}

func (s *server) botByToken(token string) *db.Bot {
	if token == "" {
		return nil
	}
	bot, err := db.GetBotByTokenHash(s.db, hashToken(token))
	if err != nil {
		log.Printf("bot auth: %v", err)
		return nil
	}
	return bot
}

func botFromContext(r *http.Request) *db.Bot {
	b, _ := r.Context().Value(botCtxKey{}).(*db.Bot)
	return b
}

func (s *server) botAuthorized(r *http.Request) bool {
	return s.botByToken(botAuthToken(r)) != nil
}

func requiresBotAuth(rest string) bool {
	if strings.HasPrefix(rest, "interactions/") || strings.HasPrefix(rest, "webhooks/") {
		return false
	}
	return true
}

// ---- Discord 形式の応答 ----

func setBotRateLimitHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-RateLimit-Limit", "50")
	h.Set("X-RateLimit-Remaining", "49")
	h.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))
	h.Set("X-RateLimit-Bucket", "noticord")
}

func writeDiscordError(w http.ResponseWriter, status, code int, message string) {
	writeJSON(w, status, map[string]any{"message": message, "code": code})
}

func writeDiscordValidation(w http.ResponseWriter, message string, errorsTree any) {
	if errorsTree == nil {
		errorsTree = map[string]any{
			"_errors": []map[string]any{{"code": "INVALID_FORM_BODY", "message": message}},
		}
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"message": message,
		"code":    50035,
		"errors":  errorsTree,
	})
}

func readBotBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBotBody)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeDiscordError(w, http.StatusRequestEntityTooLarge, 50035, "Request body too large")
		} else {
			writeDiscordError(w, http.StatusBadRequest, 50035, "Invalid Form Body")
		}
		return nil, false
	}
	return b, true
}

// ---- 手動ルーター(Discord 形式の 404/405 を返すため) ----

func (s *server) botAPIHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setBotRateLimitHeaders(w)
		rest := strings.TrimPrefix(r.URL.Path, botPrefix)
		if requiresBotAuth(rest) {
			bot := s.botByToken(botAuthToken(r))
			if bot == nil {
				writeDiscordError(w, http.StatusUnauthorized, 0, "401: Unauthorized")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), botCtxKey{}, bot))
		}
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		switch {
		case len(parts) == 1 && parts[0] == "gateway":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiGateway(w, r)
		case len(parts) == 2 && parts[0] == "gateway" && parts[1] == "bot":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiGatewayBot(w, r)
		case len(parts) == 2 && parts[0] == "users" && parts[1] == "@me":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiUsersMe(w, r)
		case len(parts) == 3 && parts[0] == "users" && parts[1] == "@me" && parts[2] == "channels":
			if r.Method != http.MethodPost {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiCreateDM(w, r)
		case len(parts) == 3 && parts[0] == "oauth2" && parts[1] == "applications" && parts[2] == "@me":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiApplicationMe(w, r)
		case len(parts) == 2 && parts[0] == "guilds":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiGuild(w, r, parts[1])
		case len(parts) == 3 && parts[0] == "guilds" && parts[2] == "channels":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiGuildChannels(w, r, parts[1])
		case len(parts) == 2 && parts[0] == "channels":
			if r.Method != http.MethodGet {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiGetChannel(w, r, parts[1])
		case len(parts) == 3 && parts[0] == "channels" && parts[2] == "messages":
			switch r.Method {
			case http.MethodGet:
				s.apiListMessages(w, r, parts[1])
			case http.MethodPost:
				s.apiCreateMessage(w, r, parts[1])
			default:
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
			}
		case len(parts) == 4 && parts[0] == "channels" && parts[2] == "messages":
			switch r.Method {
			case http.MethodGet:
				s.apiGetMessage(w, r, parts[1], parts[3])
			case http.MethodPatch:
				s.apiEditMessage(w, r, parts[1], parts[3])
			case http.MethodDelete:
				s.apiDeleteMessage(w, r, parts[1], parts[3])
			default:
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
			}
		case len(parts) == 3 && parts[0] == "channels" && parts[2] == "typing":
			if r.Method != http.MethodPost {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiTyping(w, r, parts[1])
		case len(parts) == 4 && parts[0] == "interactions" && parts[3] == "callback":
			if r.Method != http.MethodPost {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiInteractionCallback(w, r, parts[1], parts[2])
		case len(parts) == 3 && parts[0] == "webhooks":
			if r.Method != http.MethodPost {
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
				return
			}
			s.apiFollowup(w, r, parts[1], parts[2])
		case len(parts) == 5 && parts[0] == "webhooks" && parts[3] == "messages" && parts[4] == "@original":
			switch r.Method {
			case http.MethodGet:
				s.apiGetOriginal(w, r, parts[1], parts[2])
			case http.MethodPatch:
				s.apiEditOriginal(w, r, parts[1], parts[2])
			case http.MethodDelete:
				s.apiDeleteOriginal(w, r, parts[1], parts[2])
			default:
				writeDiscordError(w, http.StatusMethodNotAllowed, 0, "405: Method Not Allowed")
			}
		default:
			writeDiscordError(w, http.StatusNotFound, 0, "404: Not Found")
		}
	})
}

func (s *server) objects(r *http.Request) (*gateway.Objects, error) {
	if bot := botFromContext(r); bot != nil {
		return gateway.NewObjectsForBot(s.db, s.baseURL(r), bot)
	}
	return gateway.NewObjects(s.db, s.baseURL(r))
}

func (s *server) objectsForBot(r *http.Request, bot *db.Bot) (*gateway.Objects, error) {
	if bot != nil {
		return gateway.NewObjectsForBot(s.db, s.baseURL(r), bot)
	}
	return gateway.NewObjects(s.db, s.baseURL(r))
}

// defaultBot は既定の Bot を返す。削除済みでも従来の固定 ID を使う。
func (s *server) defaultBot() *db.Bot {
	if b, err := db.GetDefaultBot(s.db); err == nil && b != nil {
		return b
	}
	ids, err := db.LoadBotIdentity(s.db)
	if err != nil {
		return nil
	}
	return &db.Bot{ID: ids.ApplicationID, Name: "noticord"}
}

// botByID は ID から Bot を引く。削除済みの過去メッセージ等には固定名で補う。
func (s *server) botByID(id string) *db.Bot {
	if id != "" {
		if b, err := db.GetBot(s.db, id); err == nil && b != nil {
			return b
		}
		return &db.Bot{ID: id, Name: "noticord"}
	}
	return s.defaultBot()
}

func (s *server) apiGateway(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"url": s.websocketURL(r)})
}

func (s *server) apiGatewayBot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"url":    s.websocketURL(r),
		"shards": 1,
		"session_start_limit": map[string]any{
			"total":           1000,
			"remaining":       999,
			"reset_after":     86400000,
			"max_concurrency": 1,
		},
	})
}

func (s *server) apiUsersMe(w http.ResponseWriter, r *http.Request) {
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.BotUser())
}

func (s *server) apiApplicationMe(w http.ResponseWriter, r *http.Request) {
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.Application())
}

func (s *server) apiCreateDM(w http.ResponseWriter, r *http.Request) {
	// body は recipient_id を含むことがあるが、単一ユーザーなので固定の DM を返す。
	if _, ok := readBotBody(w, r); !ok {
		return
	}
	ch, err := db.EnsureBotDMChannel(s.db)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.DMChannelObject(ch))
}

func (s *server) apiGuild(w http.ResponseWriter, r *http.Request, guildID string) {
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if guildID != objs.Identity.GuildID {
		writeDiscordError(w, http.StatusNotFound, 10004, "Unknown Guild")
		return
	}
	g, err := objs.Guild(true)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *server) apiGuildChannels(w http.ResponseWriter, r *http.Request, guildID string) {
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if guildID != objs.Identity.GuildID {
		writeDiscordError(w, http.StatusNotFound, 10004, "Unknown Guild")
		return
	}
	chs, err := objs.GuildChannels()
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if chs == nil {
		chs = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, chs)
}

func (s *server) apiGetChannel(w http.ResponseWriter, r *http.Request, channelID string) {
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if channelID == objs.Identity.DMChannelID {
		ch, err := db.EnsureBotDMChannel(s.db)
		if err == nil {
			writeJSON(w, http.StatusOK, objs.DMChannelObject(ch))
			return
		}
	}
	ch, err := db.GetChannel(s.db, channelID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if ch != nil {
		writeJSON(w, http.StatusOK, objs.ChannelObject(*ch))
		return
	}
	g, err := db.GetGroup(s.db, channelID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if g != nil {
		writeJSON(w, http.StatusOK, objs.CategoryObject(*g))
		return
	}
	writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
}

func (s *server) textChannelExists(channelID string) bool {
	ch, err := db.GetChannel(s.db, channelID)
	return err == nil && ch != nil
}

// ---- メッセージ入力の検証 ----

type messageInput struct {
	Content    *string         `json:"content"`
	Embeds     json.RawMessage `json:"embeds"`
	Components json.RawMessage `json:"components"`
}

type componentButtonInput struct {
	Type        int             `json:"type"`
	Style       int             `json:"style,omitempty"`
	Label       string          `json:"label,omitempty"`
	CustomID    string          `json:"custom_id,omitempty"`
	URL         string          `json:"url,omitempty"`
	Placeholder string          `json:"placeholder,omitempty"`
	MinValues   *int            `json:"min_values,omitempty"`
	MaxValues   *int            `json:"max_values,omitempty"`
	Options     json.RawMessage `json:"options,omitempty"`
}

type selectOptionInput struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Default     bool   `json:"default,omitempty"`
}

type componentRowInput struct {
	Type       int                    `json:"type"`
	Components []componentButtonInput `json:"components"`
}

func normalizeEmbeds(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return "[]", nil
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(trimmed, &arr); err != nil {
		return "", errors.New("embeds must be an array")
	}
	if len(arr) > 10 {
		return "", errors.New("embeds must have 10 or fewer items")
	}
	for _, e := range arr {
		var obj map[string]any
		if err := json.Unmarshal(e, &obj); err != nil || obj == nil {
			return "", errors.New("each embed must be an object")
		}
	}
	b, err := json.Marshal(arr)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func normalizeComponents(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return "[]", nil
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return "", errors.New("components must be an array")
	}
	if len(rows) > 5 {
		return "", errors.New("components must have 5 or fewer action rows")
	}
	for _, r := range rows {
		var row componentRowInput
		if err := json.Unmarshal(r, &row); err != nil {
			return "", errors.New("invalid component")
		}
		if row.Type != 1 {
			return "", errors.New("only action rows (type 1) are supported at the top level")
		}
		if len(row.Components) == 0 || len(row.Components) > 5 {
			return "", errors.New("action row must contain 1 to 5 components")
		}
		hasSelect := false
		for _, c := range row.Components {
			if utf8.RuneCountInString(c.Label) > 80 {
				return "", errors.New("component label must be 80 characters or fewer")
			}
			switch c.Type {
			case 2:
				if c.Style < 1 || c.Style > 5 {
					return "", errors.New("button style must be between 1 and 5")
				}
				if c.Style == 5 {
					if !strings.HasPrefix(c.URL, "https://") && !strings.HasPrefix(c.URL, "http://") {
						return "", errors.New("link button requires an http(s) url")
					}
				} else {
					if c.CustomID == "" || len(c.CustomID) > 100 {
						return "", errors.New("button custom_id is required and must be 100 bytes or fewer")
					}
				}
			case 3:
				hasSelect = true
				if c.CustomID == "" || len(c.CustomID) > 100 {
					return "", errors.New("select menu custom_id is required and must be 100 bytes or fewer")
				}
				if utf8.RuneCountInString(c.Placeholder) > 150 {
					return "", errors.New("select placeholder must be 150 characters or fewer")
				}
				minValues := 1
				if c.MinValues != nil {
					minValues = *c.MinValues
				}
				maxValues := 1
				if c.MaxValues != nil {
					maxValues = *c.MaxValues
				}
				if minValues < 0 || minValues > 25 {
					return "", errors.New("select min_values must be between 0 and 25")
				}
				if maxValues < 1 || maxValues > 25 {
					return "", errors.New("select max_values must be between 1 and 25")
				}
				if minValues > maxValues {
					return "", errors.New("select min_values must not exceed max_values")
				}
				var opts []selectOptionInput
				if err := json.Unmarshal(c.Options, &opts); err != nil {
					return "", errors.New("select options must be an array")
				}
				if len(opts) == 0 || len(opts) > 25 {
					return "", errors.New("select options must contain 1 to 25 items")
				}
				for _, opt := range opts {
					if strings.TrimSpace(opt.Label) == "" || utf8.RuneCountInString(opt.Label) > 100 {
						return "", errors.New("select option label is required and must be 100 characters or fewer")
					}
					if opt.Value == "" || utf8.RuneCountInString(opt.Value) > 100 {
						return "", errors.New("select option value is required and must be 100 characters or fewer")
					}
					if utf8.RuneCountInString(opt.Description) > 100 {
						return "", errors.New("select option description must be 100 characters or fewer")
					}
				}
			default:
				return "", errors.New("unsupported component type")
			}
		}
		if hasSelect && len(row.Components) != 1 {
			return "", errors.New("select menu must be the only component in its action row")
		}
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func validateContent(content string) error {
	if utf8.RuneCountInString(content) > maxContentLength {
		return errors.New("content must be 2000 characters or fewer")
	}
	return nil
}

func decodeMessageInput(raw []byte) (messageInput, error) {
	var in messageInput
	if len(bytes.TrimSpace(raw)) == 0 {
		return in, errors.New("empty body")
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return in, err
	}
	return in, nil
}

// applyMessageInput は入力のうち指定された項目だけを現在値へ反映する。
func applyMessageInput(in messageInput, content, embeds, components string) (string, string, string, error) {
	if in.Content != nil {
		if err := validateContent(*in.Content); err != nil {
			return "", "", "", err
		}
		content = *in.Content
	}
	if len(bytes.TrimSpace(in.Embeds)) > 0 {
		e, err := normalizeEmbeds(in.Embeds)
		if err != nil {
			return "", "", "", err
		}
		embeds = e
	}
	if len(bytes.TrimSpace(in.Components)) > 0 {
		c, err := normalizeComponents(in.Components)
		if err != nil {
			return "", "", "", err
		}
		components = c
	}
	if embeds == "" {
		embeds = "[]"
	}
	if components == "" {
		components = "[]"
	}
	return content, embeds, components, nil
}

type messageComponentInfo struct {
	Type      int
	CustomID  string
	MinValues int
	MaxValues int
	Options   []selectOptionInput
}

func findMessageComponent(raw, customID string) *messageComponentInfo {
	if customID == "" {
		return nil
	}
	var rows []struct {
		Type       int `json:"type"`
		Components []struct {
			Type      int             `json:"type"`
			CustomID  string          `json:"custom_id"`
			MinValues *int            `json:"min_values"`
			MaxValues *int            `json:"max_values"`
			Options   json.RawMessage `json:"options"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil
	}
	for _, row := range rows {
		if row.Type != 1 {
			continue
		}
		for _, c := range row.Components {
			if (c.Type != 2 && c.Type != 3) || c.CustomID != customID {
				continue
			}
			info := &messageComponentInfo{Type: c.Type, CustomID: c.CustomID, MinValues: 1, MaxValues: 1}
			if c.MinValues != nil {
				info.MinValues = *c.MinValues
			}
			if c.MaxValues != nil {
				info.MaxValues = *c.MaxValues
			}
			if len(c.Options) > 0 {
				_ = json.Unmarshal(c.Options, &info.Options)
			}
			return info
		}
	}
	return nil
}

func messageHasCustomID(raw, customID string) bool {
	return findMessageComponent(raw, customID) != nil
}

// validateSelectValues は文字列セレクトの選択値を検証し、違反時は
// クライアントへ返す機械可読なエラーコードを返す。
func validateSelectValues(comp *messageComponentInfo, values []string) string {
	if len(values) == 0 {
		return "values_required"
	}
	minValues := comp.MinValues
	if minValues < 1 {
		// 空選択は常に拒否する。min_values=0 でも 1 件以上を求める。
		minValues = 1
	}
	maxValues := comp.MaxValues
	if maxValues < 1 {
		maxValues = 1
	}
	if len(values) < minValues {
		return "too_few_values"
	}
	if len(values) > maxValues {
		return "too_many_values"
	}
	allowed := make(map[string]bool, len(comp.Options))
	for _, opt := range comp.Options {
		allowed[opt.Value] = true
	}
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if !allowed[v] || seen[v] {
			return "invalid_values"
		}
		seen[v] = true
	}
	return ""
}

// ---- メッセージ共通処理 ----

func (s *server) createBotMessage(bot *db.Bot, channelID, content, embeds, components, raw string) (*db.Message, error) {
	if bot == nil {
		bot = s.defaultBot()
	}
	if bot == nil {
		return nil, errors.New("bot identity unavailable")
	}
	name := bot.Name
	if name == "" {
		name = "noticord"
	}
	if embeds == "" {
		embeds = "[]"
	}
	if components == "" {
		components = "[]"
	}
	m := db.Message{
		Snowflake:  snowflake.Next(),
		ChannelID:  channelID,
		Username:   name,
		AuthorID:   bot.ID,
		Content:    content,
		Embeds:     embeds,
		Components: components,
		Raw:        raw,
		CreatedAt:  s.now().Unix(),
	}
	mid, err := db.AddMessage(s.db, m)
	if err != nil {
		return nil, err
	}
	m.ID = mid
	if full, err := db.GetMessage(s.db, mid); err == nil && full != nil {
		m = *full
	}
	readGen, readGenSet := int64(0), false
	if s.fcm != nil {
		if ch, err := db.GetChannel(s.db, channelID); err == nil && ch != nil && ch.Notify {
			if g, err := db.GetChannelReadGeneration(s.db, channelID); err == nil {
				readGen, readGenSet = g, true
			} else {
				log.Printf("get channel read generation: %v", err)
			}
		} else if err != nil {
			log.Printf("get channel for notification: %v", err)
		}
	}
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "message", ChannelID: channelID, Data: m})
	}
	if h := s.botHub(); h != nil {
		h.DispatchMessageCreate(&m)
	}
	s.notifyBotMessage(&m, readGen, readGenSet)
	return &m, nil
}

// notifyBotMessage は Bot 投稿を Webhook 受信と同じ通知(Web Push / FCM)で配信する。
// チャンネルが notify=OFF(ミュート)なら送らない。
func (s *server) notifyBotMessage(m *db.Message, readGen int64, readGenSet bool) {
	chName := ""
	chNotify := true
	if ch, _ := db.GetChannel(s.db, m.ChannelID); ch != nil {
		chName = ch.Name
		chNotify = ch.Notify
	}
	if !chNotify {
		return
	}
	// Webhook 受信と同じく、通知本文は本文または embed の要約、タイトルは送信者名にする。
	var embeds []discord.Embed
	_ = json.Unmarshal([]byte(m.Embeds), &embeds)
	username, body := discord.Payload{
		Username: m.Username,
		Content:  m.Content,
		Embeds:   embeds,
	}.Notification("noticord")
	title := username
	if chName != "" {
		title = "#" + chName + " · " + username
	}
	messageID := strconv.FormatInt(m.ID, 10)
	notify.Sender{DB: s.db, FCM: s.fcm, Debug: s.cfg.Debug}.Send(push.Notification{
		Title:             title,
		Body:              body,
		URL:               "/?c=" + m.ChannelID + "&m=" + messageID,
		Tag:               "noticord-" + m.ChannelID,
		ChannelID:         m.ChannelID,
		MessageID:         messageID,
		ReadGeneration:    readGen,
		ReadGenerationSet: readGenSet,
	})
}

func (s *server) updateMessageFields(m *db.Message, content, embeds, components, raw string) (*db.Message, error) {
	edited := s.now().Unix()
	if err := db.UpdateMessageBody(s.db, m.ID, content, embeds, components, raw, edited); err != nil {
		return nil, err
	}
	m.Content = content
	m.Embeds = embeds
	m.Components = components
	m.Raw = raw
	m.EditedAt = edited
	m.Awaiting = false
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "update", ChannelID: m.ChannelID, Data: *m})
	}
	if h := s.botHub(); h != nil {
		h.DispatchMessageUpdate(m)
	}
	return m, nil
}

func (s *server) deleteMessageRecord(m *db.Message) error {
	if err := db.DeleteMessage(s.db, m.ID); err != nil {
		return err
	}
	if s.broker != nil {
		s.broker.Publish(broker.Event{Type: "delete", ChannelID: m.ChannelID, Data: map[string]any{"id": strconv.FormatInt(m.ID, 10)}})
	}
	if h := s.botHub(); h != nil {
		h.DispatchMessageDelete(m)
	}
	return nil
}

func (s *server) resolveChannelMessage(channelID, messageID string) (*db.Message, error) {
	m, err := db.GetMessageBySnowflake(s.db, messageID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		// 既存の Webhook 応答が返す数値 ID も受け付ける。
		if n, perr := strconv.ParseInt(messageID, 10, 64); perr == nil && n > 0 {
			m, err = db.GetMessage(s.db, n)
			if err != nil {
				return nil, err
			}
		}
	}
	if m == nil || m.ChannelID != channelID {
		return nil, nil
	}
	return m, nil
}

// ---- メッセージ REST ----

func (s *server) apiCreateMessage(w http.ResponseWriter, r *http.Request, channelID string) {
	if !s.textChannelExists(channelID) {
		writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
		return
	}
	body, ok := readBotBody(w, r)
	if !ok {
		return
	}
	in, err := decodeMessageInput(body)
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	content, embeds, components, err := applyMessageInput(in, "", "[]", "[]")
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	if content == "" && embeds == "[]" && components == "[]" {
		writeDiscordError(w, http.StatusBadRequest, 50006, "Cannot send an empty message")
		return
	}
	m, err := s.createBotMessage(botFromContext(r), channelID, content, embeds, components, string(body))
	if err != nil {
		log.Printf("bot create message: %v", err)
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.MessageObject(m))
}

func (s *server) apiListMessages(w http.ResponseWriter, r *http.Request, channelID string) {
	if !s.textChannelExists(channelID) {
		writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
		return
	}
	limit := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > 100 {
			writeDiscordValidation(w, "Invalid Form Body", nil)
			return
		}
		limit = n
	}
	ms, err := db.ListMessagesByChannel(s.db, channelID, limit)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	out := make([]map[string]any, 0, len(ms))
	for i := range ms {
		out = append(out, objs.MessageObject(&ms[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) apiGetMessage(w http.ResponseWriter, r *http.Request, channelID, messageID string) {
	if !s.textChannelExists(channelID) {
		writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
		return
	}
	m, err := s.resolveChannelMessage(channelID, messageID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if m == nil {
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.MessageObject(m))
}

func (s *server) apiEditMessage(w http.ResponseWriter, r *http.Request, channelID, messageID string) {
	if !s.textChannelExists(channelID) {
		writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
		return
	}
	m, err := s.resolveChannelMessage(channelID, messageID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if m == nil {
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return
	}
	body, ok := readBotBody(w, r)
	if !ok {
		return
	}
	in, err := decodeMessageInput(body)
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	content, embeds, components, err := applyMessageInput(in, m.Content, m.Embeds, m.Components)
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	if content == "" && embeds == "[]" && components == "[]" {
		writeDiscordError(w, http.StatusBadRequest, 50006, "Cannot send an empty message")
		return
	}
	m, err = s.updateMessageFields(m, content, embeds, components, string(body))
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.MessageObject(m))
}

func (s *server) apiDeleteMessage(w http.ResponseWriter, r *http.Request, channelID, messageID string) {
	if !s.textChannelExists(channelID) {
		writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
		return
	}
	m, err := s.resolveChannelMessage(channelID, messageID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if m == nil {
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return
	}
	if err := s.deleteMessageRecord(m); err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) apiTyping(w http.ResponseWriter, r *http.Request, channelID string) {
	if !s.textChannelExists(channelID) {
		writeDiscordError(w, http.StatusNotFound, 10003, "Unknown Channel")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- Interaction ----

func interactionTokenValid(i *db.Interaction, token string, now time.Time) bool {
	if i == nil || i.ExpiresAt < now.Unix() {
		return false
	}
	got := hashToken(token)
	return subtle.ConstantTimeCompare([]byte(i.TokenHash), []byte(got)) == 1
}

func (s *server) loadInteractionByPath(w http.ResponseWriter, appID, token string) *db.Interaction {
	i, err := db.GetInteractionByTokenHash(s.db, hashToken(token), appID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return nil
	}
	if !interactionTokenValid(i, token, s.now()) {
		writeDiscordError(w, http.StatusNotFound, 10062, "Unknown interaction")
		return nil
	}
	return i
}

func (s *server) apiInteractionCallback(w http.ResponseWriter, r *http.Request, interactionID, token string) {
	i, err := db.GetInteraction(s.db, interactionID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if !interactionTokenValid(i, token, s.now()) {
		writeDiscordError(w, http.StatusNotFound, 10062, "Unknown interaction")
		return
	}
	body, ok := readBotBody(w, r)
	if !ok {
		return
	}
	var cb struct {
		Type int             `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &cb); err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	switch cb.Type {
	case 4: // CHANNEL_MESSAGE_WITH_SOURCE
		in, err := decodeMessageInput(cb.Data)
		if err != nil {
			writeDiscordValidation(w, "Invalid Form Body", nil)
			return
		}
		content, embeds, components, err := applyMessageInput(in, "", "[]", "[]")
		if err != nil {
			writeDiscordValidation(w, "Invalid Form Body", nil)
			return
		}
		if content == "" && embeds == "[]" && components == "[]" {
			writeDiscordError(w, http.StatusBadRequest, 50006, "Cannot send an empty message")
			return
		}
		m, err := s.createBotMessage(s.botByID(i.ApplicationID), i.ChannelID, content, embeds, components, string(cb.Data))
		if err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
		if err := db.UpdateInteractionResponse(s.db, i.ID, "responded", cb.Type, string(cb.Data), m.ID); err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
	case 5: // DEFERRED_CHANNEL_MESSAGE_WITH_SOURCE
		if err := db.UpdateInteractionResponse(s.db, i.ID, "deferred", cb.Type, string(cb.Data), i.OriginalMessageID); err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
	case 6: // DEFERRED_UPDATE_MESSAGE
		if err := db.UpdateInteractionResponse(s.db, i.ID, "deferred", cb.Type, string(cb.Data), i.MessageID); err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
	case 7: // UPDATE_MESSAGE
		m, err := db.GetMessage(s.db, i.MessageID)
		if err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
		if m == nil {
			writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
			return
		}
		in, err := decodeMessageInput(cb.Data)
		if err != nil {
			writeDiscordValidation(w, "Invalid Form Body", nil)
			return
		}
		content, embeds, components, err := applyMessageInput(in, m.Content, m.Embeds, m.Components)
		if err != nil {
			writeDiscordValidation(w, "Invalid Form Body", nil)
			return
		}
		if content == "" && embeds == "[]" && components == "[]" {
			writeDiscordError(w, http.StatusBadRequest, 50006, "Cannot send an empty message")
			return
		}
		if _, err := s.updateMessageFields(m, content, embeds, components, string(cb.Data)); err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
		if err := db.UpdateInteractionResponse(s.db, i.ID, "responded", cb.Type, string(cb.Data), m.ID); err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
	case 9: // MODAL
		// モーダル応答を記録し、開いている画面へ broker 経由で届ける。
		if err := db.UpdateInteractionResponse(s.db, i.ID, "modal", cb.Type, string(cb.Data), i.OriginalMessageID); err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
		var modal any
		if err := json.Unmarshal(cb.Data, &modal); err == nil {
			s.broker.Publish(broker.Event{Type: "modal", ChannelID: i.ChannelID, Target: i.OriginClient, Data: map[string]any{
				"interaction_id": i.ID,
				"message_id":     strconv.FormatInt(i.MessageID, 10),
				"modal":          modal,
			}})
		}
	default:
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) apiFollowup(w http.ResponseWriter, r *http.Request, appID, token string) {
	i := s.loadInteractionByPath(w, appID, token)
	if i == nil {
		return
	}
	body, ok := readBotBody(w, r)
	if !ok {
		return
	}
	in, err := decodeMessageInput(body)
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	content, embeds, components, err := applyMessageInput(in, "", "[]", "[]")
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	if content == "" && embeds == "[]" && components == "[]" {
		writeDiscordError(w, http.StatusBadRequest, 50006, "Cannot send an empty message")
		return
	}
	m, err := s.createBotMessage(s.botByID(i.ApplicationID), i.ChannelID, content, embeds, components, string(body))
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if i.OriginalMessageID == 0 {
		_ = db.SetInteractionOriginal(s.db, i.ID, m.ID)
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.MessageObject(m))
}

func (s *server) originalMessage(w http.ResponseWriter, i *db.Interaction) *db.Message {
	if i.OriginalMessageID == 0 {
		if i.ResponseType == 5 && i.Status == "deferred" {
			return nil
		}
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return nil
	}
	m, err := db.GetMessage(s.db, i.OriginalMessageID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return nil
	}
	if m == nil {
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return nil
	}
	return m
}

func (s *server) apiGetOriginal(w http.ResponseWriter, r *http.Request, appID, token string) {
	i := s.loadInteractionByPath(w, appID, token)
	if i == nil {
		return
	}
	m := s.originalMessage(w, i)
	if m == nil {
		return
	}
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.MessageObject(m))
}

func (s *server) apiEditOriginal(w http.ResponseWriter, r *http.Request, appID, token string) {
	i := s.loadInteractionByPath(w, appID, token)
	if i == nil {
		return
	}
	body, ok := readBotBody(w, r)
	if !ok {
		return
	}
	in, err := decodeMessageInput(body)
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	var m *db.Message
	if i.OriginalMessageID != 0 {
		m, err = db.GetMessage(s.db, i.OriginalMessageID)
		if err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
	}
	if m == nil {
		// 遅延応答(type 5)でまだ実体が無い場合は、この編集で最初の応答を作る。
		if i.ResponseType != 5 || i.Status != "deferred" {
			writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
			return
		}
		content, embeds, components, err := applyMessageInput(in, "", "[]", "[]")
		if err != nil {
			writeDiscordValidation(w, "Invalid Form Body", nil)
			return
		}
		m, err = s.createBotMessage(s.botByID(i.ApplicationID), i.ChannelID, content, embeds, components, string(body))
		if err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
		_ = db.SetInteractionOriginal(s.db, i.ID, m.ID)
		_ = db.SetInteractionStatus(s.db, i.ID, "responded")
		objs, err := s.objects(r)
		if err != nil {
			writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
			return
		}
		writeJSON(w, http.StatusOK, objs.MessageObject(m))
		return
	}
	content, embeds, components, err := applyMessageInput(in, m.Content, m.Embeds, m.Components)
	if err != nil {
		writeDiscordValidation(w, "Invalid Form Body", nil)
		return
	}
	m, err = s.updateMessageFields(m, content, embeds, components, string(body))
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	_ = db.SetInteractionStatus(s.db, i.ID, "responded")
	objs, err := s.objects(r)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	writeJSON(w, http.StatusOK, objs.MessageObject(m))
}

func (s *server) apiDeleteOriginal(w http.ResponseWriter, r *http.Request, appID, token string) {
	i := s.loadInteractionByPath(w, appID, token)
	if i == nil {
		return
	}
	if i.OriginalMessageID == 0 {
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return
	}
	m, err := db.GetMessage(s.db, i.OriginalMessageID)
	if err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	if m == nil {
		writeDiscordError(w, http.StatusNotFound, 10008, "Unknown Message")
		return
	}
	if err := s.deleteMessageRecord(m); err != nil {
		writeDiscordError(w, http.StatusInternalServerError, 0, "Internal Server Error")
		return
	}
	_ = db.SetInteractionOriginal(s.db, i.ID, 0)
	w.WriteHeader(http.StatusNoContent)
}

// ---- 管理 API: PWA のボタン押下 ----

func (s *server) interactMessage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad id"})
		return
	}
	var body struct {
		CustomID string   `json:"custom_id"`
		Values   []string `json:"values"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	m, err := db.GetMessage(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if m == nil {
		// PWA は内部 ID を使うが、REST が返す snowflake でも参照できるようにする。
		m, err = db.GetMessageBySnowflake(s.db, r.PathValue("id"))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
	}
	if m == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "message not found"})
		return
	}
	comp := findMessageComponent(m.Components, body.CustomID)
	if comp == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown_component"})
		return
	}
	componentType := comp.Type
	valuesJSON := "[]"
	if componentType == 3 {
		if code := validateSelectValues(comp, body.Values); code != "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": code})
			return
		}
		b, _ := json.Marshal(body.Values)
		valuesJSON = string(b)
	}
	hub := s.botHub()
	if hub == nil || !hub.Connected() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "bot_not_connected"})
		return
	}
	ids, err := db.LoadBotIdentity(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// INTERACTION_CREATE はそのメッセージを投稿した Bot にだけ届ける。
	// Webhook 等 Bot 以外が投稿したメッセージは従来どおり既定の Bot へ送る。
	targetBotID := ids.ApplicationID
	if m.AuthorID != "" {
		targetBotID = m.AuthorID
	}
	now := s.now()
	interactionID := snowflake.Next()
	token := randToken()
	guildID := ids.GuildID
	if m.ChannelID == ids.DMChannelID {
		guildID = ""
	}
	rec := db.Interaction{
		ID:            interactionID,
		TokenHash:     hashToken(token),
		ApplicationID: targetBotID,
		GuildID:       guildID,
		ChannelID:     m.ChannelID,
		MessageID:     m.ID,
		UserID:        ids.OwnerID,
		CustomID:      body.CustomID,
		ComponentType: componentType,
		Values:        valuesJSON,
		OriginClient:  clientKeyFromRequest(r),
		Status:        "pending",
		ResponseData:  "{}",
		CreatedAt:     now.Unix(),
		ExpiresAt:     now.Add(interactionTTL).Unix(),
	}
	if err := db.CreateInteraction(s.db, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	objs, err := s.objectsForBot(r, s.botByID(targetBotID))
	if err != nil {
		_ = db.DeleteInteraction(s.db, interactionID)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	payload := objs.InteractionPayload(rec, token, m)
	if hub.DispatchToBot("INTERACTION_CREATE", targetBotID, payload) == 0 {
		_ = db.DeleteInteraction(s.db, interactionID)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "bot_not_connected"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// submitModal はモーダルへの入力を Bot へ MODAL_SUBMIT（type 5）として届ける。
// パスの ID はモーダル応答を記録した元の interaction を指す。クライアントからは
// 値だけ（custom_id → 値）を受け取り、components の組み立てと検証は、サーバーに
// 保存したモーダル定義を正としてここで行う。
func (s *server) submitModal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Values map[string]string `json:"values"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	i, err := db.GetInteraction(s.db, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if i == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "interaction_not_found"})
		return
	}
	now := s.now()
	if now.Unix() > i.ExpiresAt {
		writeJSON(w, http.StatusGone, map[string]any{"error": "interaction_expired"})
		return
	}
	modalCustomID, components, err := modalSubmitComponents(i.ResponseData, body.Values)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	hub := s.botHub()
	if hub == nil || !hub.Connected() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "bot_not_connected"})
		return
	}
	claimed, err := db.ClaimModalInteraction(s.db, i.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if !claimed {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "interaction_not_modal"})
		return
	}
	// 配送に失敗したら claim を戻し、再送信できるようにする。
	release := func() { _ = db.SetInteractionStatus(s.db, i.ID, "modal") }
	token := randToken()
	rec := db.Interaction{
		ID:            snowflake.Next(),
		TokenHash:     hashToken(token),
		ApplicationID: i.ApplicationID,
		GuildID:       i.GuildID,
		ChannelID:     i.ChannelID,
		MessageID:     i.MessageID,
		UserID:        i.UserID,
		CustomID:      modalCustomID,
		ComponentType: i.ComponentType,
		Values:        "[]",
		OriginClient:  i.OriginClient,
		Status:        "pending",
		ResponseData:  "{}",
		CreatedAt:     now.Unix(),
		ExpiresAt:     now.Add(interactionTTL).Unix(),
	}
	if err := db.CreateInteraction(s.db, rec); err != nil {
		release()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	objs, err := s.objectsForBot(r, s.botByID(i.ApplicationID))
	if err != nil {
		_ = db.DeleteInteraction(s.db, rec.ID)
		release()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	msg, _ := db.GetMessage(s.db, i.MessageID)
	payload := objs.ModalSubmitPayload(rec, token, msg, components)
	if hub.DispatchToBot("INTERACTION_CREATE", i.ApplicationID, payload) == 0 {
		_ = db.DeleteInteraction(s.db, rec.ID)
		release()
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "bot_not_connected"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// modalSubmitComponents は保存済みのモーダル定義とクライアントからの値を
// 突き合わせ、MODAL_SUBMIT 用の components を組み立てる。必須・最小長・最大長
// （文字数）の検証もここで行い、違反は機械可読なエラー文字列で返す。
func modalSubmitComponents(definition string, values map[string]string) (string, []any, error) {
	var def struct {
		CustomID   string `json:"custom_id"`
		Components []struct {
			Type       int `json:"type"`
			Components []struct {
				Type      int    `json:"type"`
				CustomID  string `json:"custom_id"`
				Required  bool   `json:"required"`
				MinLength *int   `json:"min_length"`
				MaxLength *int   `json:"max_length"`
			} `json:"components"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(definition), &def); err != nil || def.CustomID == "" {
		return "", nil, errors.New("invalid_modal_definition")
	}
	rows := make([]any, 0, len(def.Components))
	for _, row := range def.Components {
		if row.Type != 1 {
			return "", nil, errors.New("unsupported_component")
		}
		comps := make([]any, 0, len(row.Components))
		for _, c := range row.Components {
			v := values[c.CustomID]
			switch c.Type {
			case 4: // TEXT_INPUT
				if c.Required && v == "" {
					return "", nil, errors.New("missing_required")
				}
				n := utf8.RuneCountInString(v)
				if c.MinLength != nil && n < *c.MinLength {
					return "", nil, errors.New("value_too_short")
				}
				if c.MaxLength != nil && n > *c.MaxLength {
					return "", nil, errors.New("value_too_long")
				}
				comps = append(comps, map[string]any{"type": 4, "custom_id": c.CustomID, "value": v})
			case 3: // STRING_SELECT
				if c.Required && v == "" {
					return "", nil, errors.New("missing_required")
				}
				vals := []string{}
				if v != "" {
					vals = []string{v}
				}
				comps = append(comps, map[string]any{"type": 3, "custom_id": c.CustomID, "values": vals})
			default:
				return "", nil, errors.New("unsupported_component")
			}
		}
		rows = append(rows, map[string]any{"type": 1, "components": comps})
	}
	return def.CustomID, rows, nil
}
