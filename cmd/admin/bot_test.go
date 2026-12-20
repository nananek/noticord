package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"noticord/internal/broker"
	"noticord/internal/config"
	"noticord/internal/db"
	"noticord/internal/gateway"
)

var testBotBase string

func botURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return testBotBase + path
}

func newBotTestEnv(t *testing.T) (*server, http.Handler, *httptest.Server, *sql.DB, *http.Cookie, string) {
	t.Helper()
	d := newTestDB(t)
	cfg := testAdminConfig(t)
	cfg.Origin = ""
	cfg.PublicURL = ""
	hub, err := gateway.NewHub(d)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{db: d, cfg: cfg, broker: broker.New(), gateway: hub}
	hub.GatewayURL = s.websocketURL
	mux := s.routes(http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	testBotBase = srv.URL
	cookie, _ := createTestSession(t, d)
	rec := doJSON(t, mux, http.MethodPost, "/api/bot/token", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("issue token: %d %s", rec.Code, rec.Body.String())
	}
	var issued map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	token, _ := issued["token"].(string)
	if token == "" {
		t.Fatalf("issue token response had no token: %s", rec.Body.String())
	}
	return s, mux, srv, d, cookie, token
}

func botReq(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	url = botURL(url)
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bot "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, b
}

func TestBotTokenAuthAndAdminLifecycle(t *testing.T) {
	_, mux, _, d, cookie, token := newBotTestEnv(t)

	// DB には SHA-256 ハッシュだけが保存され、平文は残らない。
	hash, err := db.BotTokenHash(d)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(token))
	if hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("stored hash mismatch")
	}
	if strings.Contains(hash, token) {
		t.Fatal("plaintext token stored")
	}

	// 発行応答以降の管理 API は平文を返さない。
	rec := doJSON(t, mux, http.MethodGet, "/api/bot", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/bot: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), token) {
		t.Fatal("/api/bot leaked the plaintext token")
	}
	var info map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info["has_token"] != true || info["application_id"] == "" || info["guild_id"] == "" || info["base_url"] == "" || info["gateway_url"] == "" {
		t.Fatalf("unexpected bot info: %v", info)
	}

	// セッション Cookie だけでは Bot API に通らない。
	req := requestWithCookie(httptest.NewRequest(http.MethodGet, "/api/v10/users/@me", nil), cookie)
	unauth := httptest.NewRecorder()
	mux.ServeHTTP(unauth, req)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("session cookie authenticated Bot API: %d", unauth.Code)
	}
	var errBody map[string]any
	if err := json.Unmarshal(unauth.Body.Bytes(), &errBody); err != nil || errBody["message"] == nil || errBody["code"] == nil {
		t.Fatalf("error is not Discord shape: %s", unauth.Body.String())
	}

	// 誤ったトークンも 401。
	resp, _ := botReq(t, http.MethodGet, "/api/v10/users/@me", "wrong", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", resp.StatusCode)
	}

	// 正しいトークンで自分の情報が返る。
	resp, body := botReq(t, http.MethodGet, "/api/v10/users/@me", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("users/@me: %d %s", resp.StatusCode, body)
	}
	var me map[string]any
	if err := json.Unmarshal(body, &me); err != nil {
		t.Fatal(err)
	}
	ids, _ := db.LoadBotIdentity(d)
	if me["id"] != ids.BotUserID || me["id"] != ids.ApplicationID || me["bot"] != true {
		t.Fatalf("unexpected bot user: %s", body)
	}

	// 未対応経路は Discord 形式の 404。
	resp, body = botReq(t, http.MethodGet, "/api/v10/not-a-real-endpoint", token, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route: %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, &errBody); err != nil || errBody["message"] == nil || errBody["code"] == nil {
		t.Fatalf("unknown route error shape: %s", body)
	}

	// 再発行すると旧トークンが無効になる。
	rec = doJSON(t, mux, http.MethodPost, "/api/bot/token", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("reissue: %d", rec.Code)
	}
	if resp, _ := botReq(t, http.MethodGet, "/api/v10/users/@me", token, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token still accepted: %d", resp.StatusCode)
	}
	var reissued map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &reissued)
	newToken, _ := reissued["token"].(string)
	if resp, _ := botReq(t, http.MethodGet, "/api/v10/users/@me", newToken, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("new token rejected: %d", resp.StatusCode)
	}

	// 失効すると 401 になり、平文も消える。
	rec = doJSON(t, mux, http.MethodDelete, "/api/bot/token", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if h, _ := db.BotTokenHash(d); h != "" {
		t.Fatalf("token hash remains after revoke: %q", h)
	}
	if resp, _ := botReq(t, http.MethodGet, "/api/v10/users/@me", newToken, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token accepted: %d", resp.StatusCode)
	}
}

func TestBotRESTMessageLifecycleAndGuildDiscovery(t *testing.T) {
	_, mux, _, d, _, token := newBotTestEnv(t)
	ids, _ := db.LoadBotIdentity(d)
	ch, err := db.CreateChannel(d, "alerts", "topic")
	if err != nil {
		t.Fatal(err)
	}
	grp, err := db.CreateGroup(d, "ops")
	if err != nil {
		t.Fatal(err)
	}

	// 接続情報と自分の情報。
	resp, body := botReq(t, http.MethodGet, "/api/v10/gateway/bot", token, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"shards":1`) || !strings.Contains(string(body), "/gateway") {
		t.Fatalf("gateway/bot: %d %s", resp.StatusCode, body)
	}
	resp, body = botReq(t, http.MethodGet, "/api/v10/oauth2/applications/@me", token, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), ids.ApplicationID) {
		t.Fatalf("applications/@me: %d %s", resp.StatusCode, body)
	}

	// guild とチャンネル(グループはカテゴリ type 4)。
	resp, body = botReq(t, http.MethodGet, "/api/v10/guilds/"+ids.GuildID+"/channels", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guild channels: %d %s", resp.StatusCode, body)
	}
	var channels []map[string]any
	if err := json.Unmarshal(body, &channels); err != nil {
		t.Fatal(err)
	}
	foundCh, foundCat := false, false
	for _, c := range channels {
		if c["id"] == ch.ID && c["type"] == float64(0) {
			foundCh = true
		}
		if c["id"] == grp.ID && c["type"] == float64(4) {
			foundCat = true
		}
	}
	if !foundCh || !foundCat {
		t.Fatalf("channels missing text/category: %s", body)
	}
	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID, token, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), ch.Name) {
		t.Fatalf("get channel: %d %s", resp.StatusCode, body)
	}

	// 既存の PWA/Webhook 通知も REST の一覧に含まれる。
	if _, err := db.AddMessage(d, db.Message{ChannelID: ch.ID, TokenID: "wh", Username: "grafana", Content: "legacy alert"}); err != nil {
		t.Fatal(err)
	}

	// POST -> GET -> PATCH -> GET -> DELETE。
	components := []map[string]any{{
		"type": 1,
		"components": []map[string]any{
			{"type": 2, "style": 1, "label": "Approve", "custom_id": "approve:42"},
		},
	}}
	resp, body = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content":    "needs approval",
		"embeds":     []map[string]any{{"title": "Request", "description": "please approve"}},
		"components": components,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST message: %d %s", resp.StatusCode, body)
	}
	var posted map[string]any
	if err := json.Unmarshal(body, &posted); err != nil {
		t.Fatal(err)
	}
	mid, _ := posted["id"].(string)
	if mid == "" || posted["content"] != "needs approval" {
		t.Fatalf("unexpected POST response: %s", body)
	}
	if _, err := strconv.ParseUint(mid, 10, 64); err != nil {
		t.Fatalf("message id is not a numeric snowflake: %q", mid)
	}
	if !strings.Contains(string(body), `"custom_id":"approve:42"`) {
		t.Fatalf("components missing from response: %s", body)
	}

	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID+"/messages", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET messages: %d %s", resp.StatusCode, body)
	}
	var list []map[string]any
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected bot message + legacy message, got %d: %s", len(list), body)
	}
	if !strings.Contains(string(body), "legacy alert") || !strings.Contains(string(body), mid) {
		t.Fatalf("list missing messages: %s", body)
	}

	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"content":"needs approval"`) {
		t.Fatalf("GET single: %d %s", resp.StatusCode, body)
	}

	resp, body = botReq(t, http.MethodPatch, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, map[string]any{
		"content":    "approved",
		"components": []any{},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"content":"approved"`) || !strings.Contains(string(body), `"components":[]`) || !strings.Contains(string(body), `"edited_timestamp":`) {
		t.Fatalf("PATCH: %d %s", resp.StatusCode, body)
	}

	resp, body = botReq(t, http.MethodDelete, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE: %d %s", resp.StatusCode, body)
	}
	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, nil)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), `"code":10008`) {
		t.Fatalf("GET after delete: %d %s", resp.StatusCode, body)
	}

	// typing は 204 で空転する。
	resp, _ = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/typing", token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("typing: %d", resp.StatusCode)
	}

	// DM チャンネルは1つだけ作られる。
	resp, body = botReq(t, http.MethodPost, "/api/v10/users/@me/channels", token, map[string]any{"recipient_id": "1"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"type":1`) {
		t.Fatalf("create DM: %d %s", resp.StatusCode, body)
	}
	var dm map[string]any
	_ = json.Unmarshal(body, &dm)
	resp, body = botReq(t, http.MethodPost, "/api/v10/users/@me/channels", token, map[string]any{"recipient_id": "1"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second create DM: %d %s", resp.StatusCode, body)
	}
	var dm2 map[string]any
	_ = json.Unmarshal(body, &dm2)
	if dm["id"] != dm2["id"] {
		t.Fatalf("DM channel was not reused: %v vs %v", dm["id"], dm2["id"])
	}
	_ = mux
}

func readGatewayFrame(t *testing.T, ws *websocket.Conn) map[string]any {
	t.Helper()
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, b, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("gateway read: %v", err)
	}
	var f map[string]any
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("gateway frame %q: %v", b, err)
	}
	return f
}

func readGatewayEvent(t *testing.T, ws *websocket.Conn, eventType string) map[string]any {
	t.Helper()
	for i := 0; i < 50; i++ {
		f := readGatewayFrame(t, ws)
		if f["op"] == float64(0) && f["t"] == eventType {
			return f
		}
	}
	t.Fatalf("gateway event %s was not received", eventType)
	return nil
}

func TestGatewayIdentifyHeartbeatInteractionCallback(t *testing.T) {
	_, mux, srv, d, cookie, token := newBotTestEnv(t)
	ids, _ := db.LoadBotIdentity(d)
	ch, err := db.CreateChannel(d, "auth", "")
	if err != nil {
		t.Fatal(err)
	}

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
	}
	defer ws.Close()

	hello := readGatewayFrame(t, ws)
	if hello["op"] != float64(10) {
		t.Fatalf("expected Hello op10, got %v", hello)
	}
	if _, ok := hello["d"].(map[string]any)["heartbeat_interval"]; !ok {
		t.Fatalf("Hello missing heartbeat_interval: %v", hello)
	}

	identify := map[string]any{
		"op": 2,
		"d": map[string]any{
			"token":      token,
			"intents":    0,
			"properties": map[string]any{"os": "linux", "browser": "test", "device": "test"},
		},
	}
	if err := ws.WriteJSON(identify); err != nil {
		t.Fatal(err)
	}
	ready := readGatewayFrame(t, ws)
	if ready["op"] != float64(0) || ready["t"] != "READY" {
		t.Fatalf("expected READY dispatch, got %v", ready)
	}
	rd := ready["d"].(map[string]any)
	if rd["session_id"] == "" || rd["user"] == nil || rd["guilds"] == nil || rd["application"] == nil {
		t.Fatalf("READY missing fields: %v", rd)
	}
	if ready["s"] == nil {
		t.Fatalf("READY missing seq: %v", ready)
	}
	guildCreate := readGatewayFrame(t, ws)
	if guildCreate["op"] != float64(0) || guildCreate["t"] != "GUILD_CREATE" {
		t.Fatalf("expected GUILD_CREATE after READY, got %v", guildCreate)
	}
	gd := guildCreate["d"].(map[string]any)
	if gd["id"] != ids.GuildID || gd["channels"] == nil {
		t.Fatalf("GUILD_CREATE malformed: %v", gd)
	}

	// Heartbeat -> ACK
	if err := ws.WriteJSON(map[string]any{"op": 1, "d": nil}); err != nil {
		t.Fatal(err)
	}
	if ack := readGatewayFrame(t, ws); ack["op"] != float64(11) {
		t.Fatalf("expected Heartbeat ACK op11, got %v", ack)
	}

	// Bot がボタン付きメッセージを投稿する。
	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "approve?",
		"components": []map[string]any{{
			"type": 1,
			"components": []map[string]any{
				{"type": 2, "style": 1, "label": "Approve", "custom_id": "approve:99"},
			},
		}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post message: %d %s", resp.StatusCode, body)
	}
	// 投稿した Bot メッセージは MESSAGE_CREATE で配送される。
	if ev := readGatewayFrame(t, ws); ev["t"] != "MESSAGE_CREATE" {
		t.Fatalf("expected MESSAGE_CREATE, got %v", ev)
	}
	var posted map[string]any
	_ = json.Unmarshal(body, &posted)
	mid := posted["id"].(string)
	internalID, _ := strconv.ParseInt(mid, 10, 64)
	// 内部 ID ではなく snowflake で保存されていること。
	m, err := db.GetMessageBySnowflake(d, mid)
	if err != nil || m == nil {
		t.Fatalf("message not found by snowflake %s: %v", mid, err)
	}
	_ = internalID

	// PWA からボタンを押すと INTERACTION_CREATE が届く。
	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", map[string]any{"custom_id": "approve:99"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("interact: %d %s", rec.Code, rec.Body.String())
	}
	inter := readGatewayFrame(t, ws)
	if inter["t"] != "INTERACTION_CREATE" || inter["op"] != float64(0) {
		t.Fatalf("expected INTERACTION_CREATE, got %v", inter)
	}
	id := inter["d"].(map[string]any)
	iid, _ := id["id"].(string)
	itoken, _ := id["token"].(string)
	if iid == "" || itoken == "" || id["channel_id"] != ch.ID {
		t.Fatalf("malformed interaction: %v", id)
	}
	if id["message"] == nil {
		t.Fatalf("interaction missing original message: %v", id)
	}

	// callback type 7 で元メッセージを更新する。
	cb := map[string]any{
		"type": 7,
		"data": map[string]any{
			"content":    "approved by bot",
			"components": []any{},
		},
	}
	cbBody, _ := json.Marshal(cb)
	req, _ := http.NewRequest(http.MethodPost, botURL("/api/v10/interactions/"+iid+"/"+itoken+"/callback"), bytes.NewReader(cbBody))
	req.Header.Set("Content-Type", "application/json")
	cbResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, cbResp.Body)
	cbResp.Body.Close()
	if cbResp.StatusCode != http.StatusNoContent {
		t.Fatalf("callback status: %d", cbResp.StatusCode)
	}

	// Gateway へ MESSAGE_UPDATE が届く。
	if ev := readGatewayFrame(t, ws); ev["t"] != "MESSAGE_UPDATE" {
		t.Fatalf("expected MESSAGE_UPDATE, got %v", ev)
	}
	// REST で見ても更新済み。
	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID+"/messages/"+mid, token, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "approved by bot") {
		t.Fatalf("message not updated: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "approve:99") {
		t.Fatalf("old component remained after update: %s", body)
	}
}

func TestInteractionNotCreatedWhenBotDisconnected(t *testing.T) {
	_, mux, _, d, cookie, token := newBotTestEnv(t)
	ch, _ := db.CreateChannel(d, "auth", "")
	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "approve?",
		"components": []map[string]any{{
			"type": 1,
			"components": []map[string]any{
				{"type": 2, "style": 1, "label": "Approve", "custom_id": "approve:1"},
			},
		}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %s", resp.StatusCode, body)
	}
	var posted map[string]any
	_ = json.Unmarshal(body, &posted)
	m, _ := db.GetMessageBySnowflake(d, posted["id"].(string))
	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", map[string]any{"custom_id": "approve:1"}, cookie)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "bot_not_connected") {
		t.Fatalf("expected bot_not_connected, got %d %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := d.QueryRow("SELECT COUNT(*) FROM bot_interactions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("interaction was recorded while disconnected: %d", count)
	}
}

func TestInteractionCallbackTypesFollowupAndOriginal(t *testing.T) {
	_, mux, srv, d, cookie, token := newBotTestEnv(t)
	ids, _ := db.LoadBotIdentity(d)
	ch, _ := db.CreateChannel(d, "auth", "")

	// Webhook 由来のメッセージにボタンが付いている想定で DB に直接保存する。
	components := `[{"type":1,"components":[{"type":2,"style":1,"label":"Approve","custom_id":"go"}]}]`
	mid, err := db.AddMessage(d, db.Message{
		ChannelID: ch.ID, Username: "requester", Content: "please approve", Embeds: "[]", Components: components,
	})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := db.GetMessage(d, mid)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	readGatewayFrame(t, ws) // Hello
	if err := ws.WriteJSON(map[string]any{"op": 2, "d": map[string]any{
		"token": token, "intents": 0, "properties": map[string]any{"os": "linux"},
	}}); err != nil {
		t.Fatal(err)
	}
	readGatewayFrame(t, ws) // READY
	readGatewayFrame(t, ws) // GUILD_CREATE

	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", map[string]any{"custom_id": "go"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("interact: %d %s", rec.Code, rec.Body.String())
	}
	inter := readGatewayEvent(t, ws, "INTERACTION_CREATE")
	id := inter["d"].(map[string]any)
	iid, _ := id["id"].(string)
	itoken, _ := id["token"].(string)

	postRaw := func(path string, body any) (*http.Response, []byte) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, botURL("/api/v10/"+path), bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, out
	}
	doMethod := func(method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, botURL("/api/v10/"+path), r)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, out
	}

	// type 5 defer -> PATCH @original で本文が確定する。
	if resp, body := postRaw("interactions/"+iid+"/"+itoken+"/callback", map[string]any{"type": 5}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("defer: %d %s", resp.StatusCode, body)
	}
	// @original は Webhook 認証ではなく interaction token で操作する。
	resp, body := doMethod(http.MethodPatch, "webhooks/"+ids.ApplicationID+"/"+itoken+"/messages/@original", map[string]any{"content": "deferred result"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "deferred result") {
		t.Fatalf("PATCH @original: %d %s", resp.StatusCode, body)
	}
	resp, body = doMethod(http.MethodGet, "webhooks/"+ids.ApplicationID+"/"+itoken+"/messages/@original", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "deferred result") {
		t.Fatalf("GET @original: %d %s", resp.StatusCode, body)
	}

	// followup で追加メッセージを投稿できる。
	resp, body = postRaw("webhooks/"+ids.ApplicationID+"/"+itoken, map[string]any{"content": "followup message"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "followup message") {
		t.Fatalf("followup: %d %s", resp.StatusCode, body)
	}

	// type 9 modal は 204 で記録される。
	if rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", map[string]any{"custom_id": "go"}, cookie); rec.Code != http.StatusOK {
		t.Fatalf("second interact: %d %s", rec.Code, rec.Body.String())
	}
	inter = readGatewayEvent(t, ws, "INTERACTION_CREATE")
	id = inter["d"].(map[string]any)
	iid2, _ := id["id"].(string)
	itoken2, _ := id["token"].(string)
	if resp, body := postRaw("interactions/"+iid2+"/"+itoken2+"/callback", map[string]any{
		"type": 9,
		"data": map[string]any{"custom_id": "modal", "title": "Form", "components": []any{}},
	}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("modal callback: %d %s", resp.StatusCode, body)
	}
	var modalType int
	var modalData string
	if err := d.QueryRow("SELECT response_type, response_data FROM bot_interactions WHERE id=?", iid2).Scan(&modalType, &modalData); err != nil {
		t.Fatal(err)
	}
	if modalType != 9 || !strings.Contains(modalData, "modal") {
		t.Fatalf("modal callback not recorded: type=%d data=%q", modalType, modalData)
	}

	// type 4 は新しいメッセージを投稿する。
	if rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", map[string]any{"custom_id": "go"}, cookie); rec.Code != http.StatusOK {
		t.Fatalf("third interact: %d %s", rec.Code, rec.Body.String())
	}
	inter = readGatewayEvent(t, ws, "INTERACTION_CREATE")
	id = inter["d"].(map[string]any)
	iid3, _ := id["id"].(string)
	itoken3, _ := id["token"].(string)
	if resp, body := postRaw("interactions/"+iid3+"/"+itoken3+"/callback", map[string]any{
		"type": 4,
		"data": map[string]any{"content": "direct reply"},
	}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("type 4 callback: %d %s", resp.StatusCode, body)
	}
	resp, body = doMethod(http.MethodGet, "webhooks/"+ids.ApplicationID+"/"+itoken3+"/messages/@original", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "direct reply") {
		t.Fatalf("GET type4 @original: %d %s", resp.StatusCode, body)
	}
	if resp, _ := doMethod(http.MethodDelete, "webhooks/"+ids.ApplicationID+"/"+itoken3+"/messages/@original", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE @original: %d", resp.StatusCode)
	}
	_ = config.Admin{}
}

func TestGatewayResumeAndInvalidSession(t *testing.T) {
	_, _, srv, _, _, token := newBotTestEnv(t)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway"
	dialAndIdentify := func() (*websocket.Conn, string, float64) {
		ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		readGatewayFrame(t, ws) // Hello
		if err := ws.WriteJSON(map[string]any{"op": 2, "d": map[string]any{
			"token": token, "intents": 0, "properties": map[string]any{"os": "linux"},
		}}); err != nil {
			t.Fatal(err)
		}
		ready := readGatewayFrame(t, ws)
		sess := ready["d"].(map[string]any)["session_id"].(string)
		seq := ready["s"].(float64)
		readGatewayFrame(t, ws) // GUILD_CREATE
		return ws, sess, seq
	}

	ws, sess, _ := dialAndIdentify()
	ws.Close()
	time.Sleep(20 * time.Millisecond)

	// 同じ session を Resume できる(op 6)。
	ws2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws2.Close()
	readGatewayFrame(t, ws2) // Hello
	if err := ws2.WriteJSON(map[string]any{"op": 6, "d": map[string]any{
		"token": token, "session_id": sess, "seq": 1,
	}}); err != nil {
		t.Fatal(err)
	}
	// seq=1 なので GUILD_CREATE(s=2) が再生される。
	replayed := readGatewayFrame(t, ws2)
	if replayed["t"] != "GUILD_CREATE" || replayed["s"] != float64(2) {
		t.Fatalf("resume replay: %v", replayed)
	}

	// 存在しない session は op 9 Invalid Session。
	ws3, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws3.Close()
	readGatewayFrame(t, ws3) // Hello
	if err := ws3.WriteJSON(map[string]any{"op": 6, "d": map[string]any{
		"token": token, "session_id": "does-not-exist", "seq": 1,
	}}); err != nil {
		t.Fatal(err)
	}
	invalid := readGatewayFrame(t, ws3)
	if invalid["op"] != float64(9) {
		t.Fatalf("expected op9 Invalid Session, got %v", invalid)
	}
}
