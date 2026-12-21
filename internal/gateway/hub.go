package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"noticord/internal/db"
)

const (
	heartbeatInterval = 41250
	maxSessionEvents  = 500
	sessionIdleTTL    = 15 * time.Minute
	writeTimeout      = 5 * time.Second
)

type sessionEvent struct {
	Seq int64
	T   string
	D   json.RawMessage
}

type session struct {
	id         string
	botID      string
	seq        int64
	events     []sessionEvent
	conn       *conn
	lastActive time.Time
}

type conn struct {
	ws      *websocket.Conn
	writeMu sync.Mutex
	session *session
}

func (c *conn) writeFrame(frame map[string]any) error {
	b, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
	return c.ws.WriteMessage(websocket.TextMessage, b)
}

func (c *conn) writeOp(op int, d any) error {
	return c.writeFrame(map[string]any{"op": op, "d": d})
}

func (c *conn) writeDispatch(seq int64, t string, d json.RawMessage) error {
	return c.writeFrame(map[string]any{"op": 0, "s": seq, "t": t, "d": d})
}

// Hub は Gateway 接続とセッションを管理し、イベントを配送する。
type Hub struct {
	objects *Objects
	db      *sql.DB

	// GatewayURL は Ready の resume_gateway_url を組み立てる。
	// 未設定ならリクエストの Host とスキームから推測する。
	GatewayURL func(*http.Request) string

	mu       sync.Mutex
	sessions map[string]*session
	conns    map[*conn]struct{}
}

func NewHub(d *sql.DB) (*Hub, error) {
	objs, err := NewObjects(d, "")
	if err != nil {
		return nil, err
	}
	return &Hub{
		objects:  objs,
		db:       d,
		sessions: make(map[string]*session),
		conns:    make(map[*conn]struct{}),
	}, nil
}

// UserObject など、REST 側と同じ変換器を返す。
func (h *Hub) Objects() *Objects { return h.objects }

// Connected は認証済みの Gateway 接続が1つ以上あるかを返す。
func (h *Hub) Connected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns) > 0
}

// ActiveCount は認証済み接続数を返す。
func (h *Hub) ActiveCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// TokenValid は Bot トークンが現在有効かを返す。
func (h *Hub) TokenValid(token string) bool {
	return h.botByToken(token) != nil
}

// botByToken はトークンから Bot を特定する。ハッシュは DB に保存された値と照合する。
func (h *Hub) botByToken(token string) *db.Bot {
	// Identify では discordgo など実ライブラリが "Bot " 前置き付きの
	// トークンを送るため、REST の認証と同じく前置きを取り除く。
	if len(token) > 4 && strings.EqualFold(token[:4], "Bot ") {
		token = strings.TrimSpace(token[4:])
	}
	if token == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(token))
	bot, err := db.GetBotByTokenHash(h.db, hex.EncodeToString(sum[:]))
	if err != nil {
		log.Printf("gateway bot auth: %v", err)
		return nil
	}
	return bot
}

func (h *Hub) pruneLocked(now time.Time) {
	for id, s := range h.sessions {
		if s.conn == nil && now.Sub(s.lastActive) > sessionIdleTTL {
			delete(h.sessions, id)
		}
	}
}

func (h *Hub) appendEventLocked(s *session, t string, raw json.RawMessage) {
	s.seq++
	s.events = append(s.events, sessionEvent{Seq: s.seq, T: t, D: raw})
	if len(s.events) > maxSessionEvents {
		s.events = s.events[len(s.events)-maxSessionEvents:]
	}
	s.lastActive = time.Now()
}

// Dispatch は全セッションへイベントを配送する。認証済み接続へ送れた数を返す。
// 未接続のセッションにも seq を進めてログへ残すため、Resume で再送できる。
func (h *Hub) Dispatch(t string, data any) int {
	raw, err := json.Marshal(data)
	if err != nil {
		log.Printf("gateway dispatch marshal %s: %v", t, err)
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneLocked(time.Now())
	delivered := 0
	for _, s := range h.sessions {
		h.appendEventLocked(s, t, raw)
		if s.conn != nil {
			if err := s.conn.writeDispatch(s.seq, t, raw); err != nil {
				log.Printf("gateway dispatch write: %v", err)
			} else {
				delivered++
			}
		}
	}
	return delivered
}

// DispatchToActive は現在つながっている接続があるときだけ配送する。
func (h *Hub) DispatchToActive(t string, data any) int {
	if !h.Connected() {
		return 0
	}
	return h.Dispatch(t, data)
}

// DispatchToBot は指定した Bot のセッションへだけイベントを配送する。
// 認証済み接続へ送れた数を返す。
func (h *Hub) DispatchToBot(t, botID string, data any) int {
	if botID == "" {
		return 0
	}
	raw, err := json.Marshal(data)
	if err != nil {
		log.Printf("gateway dispatch %s marshal: %v", t, err)
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneLocked(time.Now())
	delivered := 0
	for _, s := range h.sessions {
		if s.botID != botID {
			continue
		}
		h.appendEventLocked(s, t, raw)
		if s.conn != nil {
			if err := s.conn.writeDispatch(s.seq, t, raw); err != nil {
				log.Printf("gateway dispatch write: %v", err)
			} else {
				delivered++
			}
		}
	}
	return delivered
}

// DisconnectAll は接続中の Gateway を閉じ、セッションも破棄する。
func (h *Hub) DisconnectAll() {
	h.mu.Lock()
	list := make([]*conn, 0, len(h.conns))
	for c := range h.conns {
		list = append(list, c)
	}
	h.sessions = make(map[string]*session)
	h.mu.Unlock()
	closeConnections(list)
}

// DisconnectBot は指定した Bot の Gateway 接続を閉じ、そのセッションを破棄する
// (トークン再発行・削除時)。他の Bot の接続は維持する。
func (h *Hub) DisconnectBot(botID string) {
	if botID == "" {
		return
	}
	h.mu.Lock()
	list := make([]*conn, 0)
	for id, s := range h.sessions {
		if s.botID != botID {
			continue
		}
		if c := s.conn; c != nil {
			list = append(list, c)
			delete(h.conns, c)
			c.session = nil
		}
		delete(h.sessions, id)
	}
	h.mu.Unlock()
	closeConnections(list)
}

func closeConnections(list []*conn) {
	for _, c := range list {
		c.writeMu.Lock()
		_ = c.ws.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(4004, "Authentication failed"),
			time.Now().Add(time.Second))
		c.writeMu.Unlock()
		_ = c.ws.Close()
	}
}

func (h *Hub) detach(c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns, c)
	if c.session != nil && c.session.conn == c {
		c.session.conn = nil
		c.session.lastActive = time.Now()
	}
}

func (h *Hub) gatewayURL(r *http.Request) string {
	if h.GatewayURL != nil {
		return h.GatewayURL(r)
	}
	return websocketURLFromRequest(r)
}

func websocketURLFromRequest(r *http.Request) string {
	scheme := "ws"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "wss"
	}
	return scheme + "://" + r.Host + "/gateway"
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// Tailnet 内の Bot からの接続だけを受け付ける。認証は Identify で行う。
	CheckOrigin: func(r *http.Request) bool { return true },
}

type gatewayEnvelope struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d,omitempty"`
	S  *int64          `json:"s,omitempty"`
	T  string          `json:"t,omitempty"`
}

// ServeWS は GET /gateway の WebSocket を処理する。
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &conn{ws: ws}
	defer func() {
		h.detach(c)
		_ = ws.Close()
	}()
	ws.SetReadLimit(1 << 20)

	if err := c.writeOp(10, map[string]any{"heartbeat_interval": heartbeatInterval}); err != nil {
		return
	}

	for {
		_, msg, err := ws.ReadMessage()
		if err != nil {
			return
		}
		var env gatewayEnvelope
		if err := json.Unmarshal(msg, &env); err != nil {
			continue
		}
		switch env.Op {
		case 1: // Heartbeat
			if err := c.writeOp(11, nil); err != nil {
				return
			}
		case 2: // Identify
			if !h.identify(c, env.D, r) {
				closeWithCode(c, 4004, "Authentication failed")
				return
			}
		case 6: // Resume
			if !h.resume(c, env.D, r) {
				// Invalid Session は resume 内で送信済み。接続を閉じる。
				return
			}
		default:
			// 未対応 op は無視する(Hello 直後の Heartbeat 等は上で処理)。
		}
	}
}

func closeWithCode(c *conn, code int, reason string) {
	c.writeMu.Lock()
	_ = c.ws.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
	c.writeMu.Unlock()
}

func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(b[:])
}

func (h *Hub) identify(c *conn, rawD json.RawMessage, r *http.Request) bool {
	var d struct {
		Token      string         `json:"token"`
		Intents    int            `json:"intents"`
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(rawD, &d); err != nil {
		return false
	}
	bot := h.botByToken(d.Token)
	if bot == nil {
		return false
	}
	if c.session != nil {
		return false
	}
	id, err := db.LoadBotIdentity(h.db)
	if err != nil {
		log.Printf("gateway identity: %v", err)
		return false
	}
	objs, err := NewObjectsForBot(h.db, h.objects.BaseURL, bot)
	if err != nil {
		log.Printf("gateway objects: %v", err)
		return false
	}
	sess := &session{id: newSessionID(), botID: bot.ID, lastActive: time.Now()}
	guild, err := objs.Guild(true)
	if err != nil {
		log.Printf("gateway guild: %v", err)
		return false
	}
	ready := map[string]any{
		"v":                  10,
		"user":               objs.BotUser(),
		"guilds":             []any{map[string]any{"id": id.GuildID, "unavailable": true}},
		"session_id":         sess.id,
		"resume_gateway_url": h.gatewayURL(r),
		"shard":              []int{0, 1},
		"application":        map[string]any{"id": bot.ID, "flags": 0},
	}
	readyRaw, err := json.Marshal(ready)
	if err != nil {
		return false
	}
	guildRaw, err := json.Marshal(guild)
	if err != nil {
		return false
	}

	h.mu.Lock()
	h.pruneLocked(time.Now())
	h.sessions[sess.id] = sess
	sess.conn = c
	c.session = sess
	h.conns[c] = struct{}{}
	h.appendEventLocked(sess, "READY", readyRaw)
	seqReady := sess.seq
	h.appendEventLocked(sess, "GUILD_CREATE", guildRaw)
	seqGuild := sess.seq
	// 他のイベントが先に届かないよう、ロックを持ったまま順に書き出す。
	err = c.writeDispatch(seqReady, "READY", readyRaw)
	if err == nil {
		err = c.writeDispatch(seqGuild, "GUILD_CREATE", guildRaw)
	}
	h.mu.Unlock()
	return err == nil
}

// resume は op 6 Resume を処理する。再開できない場合は op 9 Invalid Session を送る。
func (h *Hub) resume(c *conn, rawD json.RawMessage, _ *http.Request) bool {
	var d struct {
		Token     string `json:"token"`
		SessionID string `json:"session_id"`
		Seq       *int64 `json:"seq"`
	}
	if err := json.Unmarshal(rawD, &d); err != nil {
		_ = c.writeOp(9, false)
		return false
	}
	bot := h.botByToken(d.Token)
	if bot == nil {
		return false
	}
	seq := int64(0)
	if d.Seq != nil {
		seq = *d.Seq
	}

	h.mu.Lock()
	h.pruneLocked(time.Now())
	sess := h.sessions[d.SessionID]
	if sess == nil || sess.botID != bot.ID || seq < 0 || seq > sess.seq {
		h.mu.Unlock()
		_ = c.writeOp(9, false)
		return false
	}
	// 保持しているログより古い seq へは戻れない。
	if len(sess.events) > 0 && seq < sess.events[0].Seq-1 {
		h.mu.Unlock()
		_ = c.writeOp(9, false)
		return false
	}
	replay := make([]sessionEvent, 0, len(sess.events))
	for _, ev := range sess.events {
		if ev.Seq > seq {
			replay = append(replay, ev)
		}
	}
	if sess.conn != nil && sess.conn != c {
		delete(h.conns, sess.conn)
		sess.conn.session = nil
	}
	sess.conn = c
	c.session = sess
	sess.lastActive = time.Now()
	h.conns[c] = struct{}{}
	// 再生中に新しいイベントが割り込まないよう、ロックを持ったまま書き出す。
	var err error
	for _, ev := range replay {
		if err = c.writeDispatch(ev.Seq, ev.T, ev.D); err != nil {
			break
		}
	}
	h.mu.Unlock()
	return err == nil
}
