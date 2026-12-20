package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"noticord/internal/broker"
	"noticord/internal/db"
	"noticord/internal/gateway"
)

func createTestBot(t *testing.T, mux http.Handler, cookie *http.Cookie, name string) (string, string) {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/bots", map[string]any{"name": name}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("create bot: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	token, _ := created["token"].(string)
	if id == "" || token == "" {
		t.Fatalf("create bot response missing id/token: %s", rec.Body.String())
	}
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		t.Fatalf("bot id is not a snowflake: %q", id)
	}
	return id, token
}

func TestMultipleBotsAuthAndMessageAuthor(t *testing.T) {
	_, mux, _, d, cookie, token1 := newBotTestEnv(t)
	ids, err := db.LoadBotIdentity(d)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := db.CreateChannel(d, "multi", "")
	if err != nil {
		t.Fatal(err)
	}

	botID, token2 := createTestBot(t, mux, cookie, "helper")
	if botID == ids.ApplicationID || botID == "" {
		t.Fatalf("new bot id overlaps default: %q vs %q", botID, ids.ApplicationID)
	}

	// 管理 API は平文トークンもハッシュも返さず、既定の Bot を含む一覧を返す。
	rec := doJSON(t, mux, http.MethodGet, "/api/bots", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list bots: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), token1) || strings.Contains(rec.Body.String(), token2) {
		t.Fatal("/api/bots leaked a plaintext token")
	}
	var bots []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &bots); err != nil {
		t.Fatal(err)
	}
	if len(bots) != 2 {
		t.Fatalf("bots = %v", bots)
	}
	foundNew, foundDefault := false, false
	for _, b := range bots {
		if b["id"] == botID && b["name"] == "helper" && b["has_token"] == true {
			foundNew = true
		}
		if b["id"] == ids.ApplicationID && b["is_default"] == true {
			foundDefault = true
		}
		if _, hasHash := b["token_hash"]; hasHash {
			t.Fatal("token_hash exposed by /api/bots")
		}
	}
	if !foundNew || !foundDefault {
		t.Fatalf("bots list missing entries: %v", bots)
	}

	// 2 つの Bot トークンはそれぞれ自分の ID を返す。
	resp, body := botReq(t, http.MethodGet, "/api/v10/users/@me", token2, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("users/@me bot2: %d %s", resp.StatusCode, body)
	}
	var me map[string]any
	_ = json.Unmarshal(body, &me)
	if me["id"] != botID || me["username"] != "helper" || me["bot"] != true {
		t.Fatalf("bot2 user = %s", body)
	}
	resp, body = botReq(t, http.MethodGet, "/api/v10/oauth2/applications/@me", token2, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), botID) {
		t.Fatalf("bot2 application: %d %s", resp.StatusCode, body)
	}
	resp, body = botReq(t, http.MethodGet, "/api/v10/users/@me", token1, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), ids.ApplicationID) {
		t.Fatalf("default users/@me: %d %s", resp.StatusCode, body)
	}

	// Bot ごとにメッセージの author / application_id が変わる。
	resp, body = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token2, map[string]any{"content": "from helper"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post as bot2: %d %s", resp.StatusCode, body)
	}
	var posted map[string]any
	_ = json.Unmarshal(body, &posted)
	author := posted["author"].(map[string]any)
	if author["id"] != botID || author["username"] != "helper" || author["bot"] != true {
		t.Fatalf("bot2 message author = %v", author)
	}
	if posted["application_id"] != botID {
		t.Fatalf("bot2 message application_id = %v", posted["application_id"])
	}

	resp, body = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token1, map[string]any{"content": "from default"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post as default: %d %s", resp.StatusCode, body)
	}
	posted = nil
	_ = json.Unmarshal(body, &posted)
	author = posted["author"].(map[string]any)
	if author["id"] != ids.ApplicationID || author["username"] != "noticord" {
		t.Fatalf("default message author = %v", author)
	}

	// 別 Bot から見ても同じ author になる。
	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID+"/messages", token1, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"id":"`+botID+`"`) || !strings.Contains(string(body), `"username":"helper"`) {
		t.Fatalf("message list author mismatch: %d %s", resp.StatusCode, body)
	}

	// 名前変更は管理 API と Bot API の両方へ反映される。
	rec = doJSON(t, mux, http.MethodPatch, "/api/bots/"+botID, map[string]any{"name": "renamed"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename bot: %d %s", rec.Code, rec.Body.String())
	}
	resp, body = botReq(t, http.MethodGet, "/api/v10/users/@me", token2, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"username":"renamed"`) {
		t.Fatalf("renamed bot user: %d %s", resp.StatusCode, body)
	}
}

func dialBotGateway(t *testing.T, srv *httptest.Server, token string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway"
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
	if ready := readGatewayFrame(t, ws); ready["t"] != "READY" {
		t.Fatalf("expected READY, got %v", ready)
	}
	if guild := readGatewayFrame(t, ws); guild["t"] != "GUILD_CREATE" {
		t.Fatalf("expected GUILD_CREATE, got %v", guild)
	}
	return ws
}

func TestBotRenameReissueDeleteLifecycle(t *testing.T) {
	_, mux, srv, d, cookie, token1 := newBotTestEnv(t)
	ch, err := db.CreateChannel(d, "lifecycle", "")
	if err != nil {
		t.Fatal(err)
	}
	botID, token2 := createTestBot(t, mux, cookie, "worker")

	rec := doJSON(t, mux, http.MethodPatch, "/api/bots/"+botID, map[string]any{"name": "worker2"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}

	// 再発行すると旧トークンは使えず、他 Bot のトークンは残る。
	rec = doJSON(t, mux, http.MethodPost, "/api/bots/"+botID+"/token", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("reissue: %d %s", rec.Code, rec.Body.String())
	}
	var issued map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &issued)
	token3, _ := issued["token"].(string)
	if token3 == "" || token3 == token2 {
		t.Fatalf("reissue token = %q", token3)
	}
	if resp, _ := botReq(t, http.MethodGet, "/api/v10/users/@me", token2, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old bot token still accepted: %d", resp.StatusCode)
	}
	if resp, body := botReq(t, http.MethodGet, "/api/v10/users/@me", token3, nil); resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"username":"worker2"`) {
		t.Fatalf("new bot token rejected: %d %s", resp.StatusCode, body)
	}

	ws := dialBotGateway(t, srv, token3)
	defer ws.Close()

	// 削除前のメッセージは残る。
	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token3, map[string]any{"content": "before delete"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post before delete: %d %s", resp.StatusCode, body)
	}
	readGatewayFrame(t, ws) // MESSAGE_CREATE

	rec = doJSON(t, mux, http.MethodDelete, "/api/bots/"+botID, nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete bot: %d %s", rec.Code, rec.Body.String())
	}
	if resp, _ := botReq(t, http.MethodGet, "/api/v10/users/@me", token3, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("deleted bot token accepted: %d", resp.StatusCode)
	}
	// 削除でその Bot の Gateway 接続が切れる。
	_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := ws.ReadMessage(); err == nil {
		t.Fatal("gateway connection stayed open after bot deletion")
	}

	// 他 Bot は影響を受けない。
	if resp, body := botReq(t, http.MethodGet, "/api/v10/users/@me", token1, nil); resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"bot":true`) {
		t.Fatalf("default bot broke after deleting another bot: %d %s", resp.StatusCode, body)
	}

	// 過去のメッセージは残り、author の表示名も保持される。
	resp, body = botReq(t, http.MethodGet, "/api/v10/channels/"+ch.ID+"/messages", token1, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list after delete: %d %s", resp.StatusCode, body)
	}
	var list []map[string]any
	_ = json.Unmarshal(body, &list)
	if len(list) != 1 || list[0]["content"] != "before delete" {
		t.Fatalf("message list after delete = %s", body)
	}
	author := list[0]["author"].(map[string]any)
	if author["id"] != botID || author["username"] != "worker2" {
		t.Fatalf("author changed after delete: %v", author)
	}
}

func TestGatewayDeliversInteractionOnlyToPostingBot(t *testing.T) {
	_, mux, srv, d, cookie, token1 := newBotTestEnv(t)
	ids, err := db.LoadBotIdentity(d)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := db.CreateChannel(d, "routing", "")
	if err != nil {
		t.Fatal(err)
	}
	botID, token2 := createTestBot(t, mux, cookie, "poster")

	wsDefault := dialBotGateway(t, srv, token1)
	defer wsDefault.Close()
	wsOther := dialBotGateway(t, srv, token2)
	defer wsOther.Close()

	postWithButton := func(token, content string) *db.Message {
		t.Helper()
		resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
			"content": content,
			"components": []map[string]any{{
				"type": 1,
				"components": []map[string]any{
					{"type": 2, "style": 1, "label": "Go", "custom_id": "go"},
				},
			}},
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("post message: %d %s", resp.StatusCode, body)
		}
		var posted map[string]any
		_ = json.Unmarshal(body, &posted)
		m, err := db.GetMessageBySnowflake(d, posted["id"].(string))
		if err != nil || m == nil {
			t.Fatalf("message not found: %v", err)
		}
		return m
	}
	drainMessageCreate := func(ws *websocket.Conn, content string) {
		t.Helper()
		ev := readGatewayFrame(t, ws)
		if ev["t"] != "MESSAGE_CREATE" || ev["d"].(map[string]any)["content"] != content {
			t.Fatalf("expected MESSAGE_CREATE %q, got %v", content, ev)
		}
	}

	// Bot が投稿したメッセージの MESSAGE_CREATE は接続中の全 Bot に届く。
	mBot := postWithButton(token2, "bot question")
	drainMessageCreate(wsDefault, "bot question")
	drainMessageCreate(wsOther, "bot question")

	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mBot.ID, 10)+"/interact", map[string]any{"custom_id": "go"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("interact bot message: %d %s", rec.Code, rec.Body.String())
	}
	inter := readGatewayFrame(t, wsOther)
	if inter["t"] != "INTERACTION_CREATE" || inter["d"].(map[string]any)["application_id"] != botID {
		t.Fatalf("posting bot did not receive interaction: %v", inter)
	}
	// 既定の Bot には INTERACTION_CREATE が届いていない(sentinel の MESSAGE_CREATE が次に来る)。
	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token1, map[string]any{"content": "sentinel 1"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sentinel 1: %d %s", resp.StatusCode, body)
	}
	drainMessageCreate(wsDefault, "sentinel 1")
	drainMessageCreate(wsOther, "sentinel 1")

	// 既定の Bot が投稿した場合は既定の Bot にだけ届く。
	mDefault := postWithButton(token1, "default question")
	drainMessageCreate(wsDefault, "default question")
	drainMessageCreate(wsOther, "default question")

	rec = doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(mDefault.ID, 10)+"/interact", map[string]any{"custom_id": "go"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("interact default message: %d %s", rec.Code, rec.Body.String())
	}
	inter = readGatewayFrame(t, wsDefault)
	if inter["t"] != "INTERACTION_CREATE" || inter["d"].(map[string]any)["application_id"] != ids.ApplicationID {
		t.Fatalf("default bot did not receive interaction: %v", inter)
	}
	resp, body = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token1, map[string]any{"content": "sentinel 2"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sentinel 2: %d %s", resp.StatusCode, body)
	}
	drainMessageCreate(wsOther, "sentinel 2")
	drainMessageCreate(wsDefault, "sentinel 2")
}

func TestLegacyBotTokenMigrationWorksInAdminAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	d0, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := db.LoadBotIdentity(d0)
	if err != nil {
		t.Fatal(err)
	}
	const legacyToken = "legacy-token-value"
	if _, err := d0.Exec("DELETE FROM bots"); err != nil {
		t.Fatal(err)
	}
	if _, err := d0.Exec("DELETE FROM config WHERE key='bot_default_initialized'"); err != nil {
		t.Fatal(err)
	}
	if _, err := d0.Exec("INSERT OR REPLACE INTO config(key,value) VALUES('bot_token_hash',?)", hashToken(legacyToken)); err != nil {
		t.Fatal(err)
	}
	if _, err := d0.Exec("INSERT OR REPLACE INTO config(key,value) VALUES('bot_token_issued_at','1700000000')"); err != nil {
		t.Fatal(err)
	}
	if err := d0.Close(); err != nil {
		t.Fatal(err)
	}

	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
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
	defer srv.Close()
	testBotBase = srv.URL

	// 旧トークンがそのまま使え、既定の Bot として引き継がれている。
	resp, body := botReq(t, http.MethodGet, "/api/v10/users/@me", legacyToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy token rejected: %d %s", resp.StatusCode, body)
	}
	var me map[string]any
	_ = json.Unmarshal(body, &me)
	if me["id"] != ids.ApplicationID || me["username"] != "noticord" {
		t.Fatalf("migrated bot user = %s", body)
	}

	cookie, _ := createTestSession(t, d)
	rec := doJSON(t, mux, http.MethodGet, "/api/bots", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list bots: %d %s", rec.Code, rec.Body.String())
	}
	var bots []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &bots)
	if len(bots) != 1 || bots[0]["id"] != ids.ApplicationID || bots[0]["is_default"] != true || bots[0]["has_token"] != true {
		t.Fatalf("migrated bots = %s", rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodGet, "/api/bot", nil, cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"has_token":true`) {
		t.Fatalf("legacy bot info = %d %s", rec.Code, rec.Body.String())
	}
	// 念のため plaintext が管理 API 応答に含まれないこと。
	if strings.Contains(rec.Body.String(), legacyToken) {
		t.Fatal("legacy token leaked from /api/bot")
	}
}
