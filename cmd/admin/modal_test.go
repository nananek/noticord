package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"noticord/internal/broker"
	"noticord/internal/db"
)

func TestEventForClient(t *testing.T) {
	if !eventForClient(broker.Event{}, "session:x") {
		t.Fatal("untargeted events must reach everyone")
	}
	if !eventForClient(broker.Event{Target: "session:x"}, "session:x") {
		t.Fatal("targeted event must reach its client")
	}
	if eventForClient(broker.Event{Target: "session:x"}, "session:y") {
		t.Fatal("targeted event must not reach other clients")
	}
	if eventForClient(broker.Event{Target: "session:x"}, "") {
		t.Fatal("targeted event must not reach unidentified clients")
	}
}

// TestModalCallbackPublishesAndSubmitDispatches は、ボタン押下 → モーダル応答
// （type 9）の SSE 配送 → クライアントからの送信 → MODAL_SUBMIT（type 5）の
// Bot への配送までを通しで確認する。
func TestModalCallbackPublishesAndSubmitDispatches(t *testing.T) {
	s, mux, srv, d, cookie, token := newBotTestEnv(t)
	ch, _ := db.CreateChannel(d, "auth", "")
	components := `[{"type":1,"components":[{"type":2,"style":1,"label":"Ask","custom_id":"ask"}]}]`
	mid, err := db.AddMessage(d, db.Message{
		ChannelID: ch.ID, Username: "requester", Content: "please", Embeds: "[]", Components: components,
	})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := db.GetMessage(d, mid)

	events, cancel := s.broker.Subscribe()
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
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

	// ボタン押下で INTERACTION_CREATE（type 3）が届く。
	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact",
		map[string]any{"custom_id": "ask"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("interact: %d %s", rec.Code, rec.Body.String())
	}
	inter := readGatewayEvent(t, ws, "INTERACTION_CREATE")
	idata := inter["d"].(map[string]any)
	if idata["type"] != float64(3) {
		t.Fatalf("interaction type = %v, want 3", idata["type"])
	}
	iid, _ := idata["id"].(string)
	itoken, _ := idata["token"].(string)
	if iid == "" || itoken == "" {
		t.Fatalf("malformed interaction: %v", idata)
	}

	// Bot がモーダル（type 9）で応答する。
	modal := map[string]any{
		"custom_id": "question:1",
		"title":     "質問を返す",
		"components": []any{map[string]any{
			"type": 1,
			"components": []any{map[string]any{
				"type": 4, "custom_id": "answer", "label": "質問", "style": 1, "required": true, "max_length": 100,
			}},
		}},
	}
	resp, body := botReq(t, http.MethodPost, "/api/v10/interactions/"+iid+"/"+itoken+"/callback", "",
		map[string]any{"type": 9, "data": modal})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("modal callback: %d %s", resp.StatusCode, body)
	}

	// SSE 購読者へ modal イベントが届く。宛先は操作したクライアント
	// （このテストでは cookie のセッション）だけに絞られている。
	select {
	case ev := <-events:
		if ev.Type != "modal" {
			t.Fatalf("event type = %q, want modal", ev.Type)
		}
		if want := "session:" + hashToken(cookie.Value); ev.Target != want {
			t.Fatalf("event target = %q, want %q", ev.Target, want)
		}
		data, ok := ev.Data.(map[string]any)
		if !ok {
			t.Fatalf("event data type %T", ev.Data)
		}
		if data["interaction_id"] != iid {
			t.Fatalf("event interaction_id = %v, want %v", data["interaction_id"], iid)
		}
		md, ok := data["modal"].(map[string]any)
		if !ok || md["custom_id"] != "question:1" {
			t.Fatalf("event modal = %v", data["modal"])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("modal event was not published")
	}

	// クライアントが値を送信すると MODAL_SUBMIT（type 5）が Bot へ届く。
	rec = doJSON(t, mux, http.MethodPost, "/api/interactions/"+iid+"/submit",
		map[string]any{"values": map[string]string{"answer": "進捗はどうですか"}}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body.String())
	}
	submit := readGatewayEvent(t, ws, "INTERACTION_CREATE")
	sdata := submit["d"].(map[string]any)
	if sdata["type"] != float64(5) {
		t.Fatalf("submit type = %v, want 5", sdata["type"])
	}
	sd := sdata["data"].(map[string]any)
	if sd["custom_id"] != "question:1" {
		t.Fatalf("submit custom_id = %v", sd["custom_id"])
	}
	rows := sd["components"].([]any)
	comp := rows[0].(map[string]any)["components"].([]any)[0].(map[string]any)
	if comp["custom_id"] != "answer" || comp["value"] != "進捗はどうですか" {
		t.Fatalf("submit component = %v", comp)
	}

	// 二重送信は 409。
	rec = doJSON(t, mux, http.MethodPost, "/api/interactions/"+iid+"/submit",
		map[string]any{"values": map[string]string{"answer": "again"}}, cookie)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second submit: %d %s", rec.Code, rec.Body.String())
	}

	// 存在しない interaction は 404。
	rec = doJSON(t, mux, http.MethodPost, "/api/interactions/999999999999999999/submit",
		map[string]any{"values": map[string]string{}}, cookie)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown submit: %d %s", rec.Code, rec.Body.String())
	}
}

func TestModalSubmitComponents(t *testing.T) {
	def := `{"custom_id":"m1","title":"T","components":[{"type":1,"components":[` +
		`{"type":4,"custom_id":"answer","label":"Q","style":1,"required":true,"max_length":5},` +
		`{"type":4,"custom_id":"note","label":"N","style":2}]}]}`

	cid, rows, err := modalSubmitComponents(def, map[string]string{"answer": "hello"})
	if err != nil {
		t.Fatalf("valid submit: %v", err)
	}
	if cid != "m1" || len(rows) != 1 {
		t.Fatalf("cid=%q rows=%v", cid, rows)
	}
	comps := rows[0].(map[string]any)["components"].([]any)
	if comps[0].(map[string]any)["value"] != "hello" || comps[1].(map[string]any)["value"] != "" {
		t.Fatalf("components = %v", comps)
	}

	if _, _, err := modalSubmitComponents(def, map[string]string{}); err == nil || err.Error() != "missing_required" {
		t.Fatalf("missing required: err = %v", err)
	}
	// max_length はバイト数ではなく文字数で数える。
	if _, _, err := modalSubmitComponents(def, map[string]string{"answer": "あいうえおか"}); err == nil || err.Error() != "value_too_long" {
		t.Fatalf("too long: err = %v", err)
	}

	defSel := `{"custom_id":"m2","components":[{"type":1,"components":[` +
		`{"type":3,"custom_id":"choice","required":true,"options":[{"label":"A","value":"a"}]}]}]}`
	_, rows, err = modalSubmitComponents(defSel, map[string]string{"choice": "a"})
	if err != nil {
		t.Fatalf("select submit: %v", err)
	}
	sel := rows[0].(map[string]any)["components"].([]any)[0].(map[string]any)
	vals, _ := json.Marshal(sel["values"])
	if string(vals) != `["a"]` {
		t.Fatalf("select values = %s", vals)
	}

	defBad := `{"custom_id":"m3","components":[{"type":1,"components":[{"type":2,"custom_id":"b"}]}]}`
	if _, _, err := modalSubmitComponents(defBad, map[string]string{}); err == nil || err.Error() != "unsupported_component" {
		t.Fatalf("unsupported: err = %v", err)
	}
	if _, _, err := modalSubmitComponents(`{}`, nil); err == nil || err.Error() != "invalid_modal_definition" {
		t.Fatalf("invalid definition: err = %v", err)
	}
}
