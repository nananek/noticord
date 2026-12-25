package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"noticord/internal/db"
)

func TestNormalizeComponentsSelectValidation(t *testing.T) {
	valid := `[{"type":1,"components":[{"type":3,"custom_id":"v","placeholder":"選んでください","min_values":1,"max_values":2,"options":[{"label":"一つ目","value":"0","description":"最初の選択肢"},{"label":"二つ目","value":"1"}]}]}]`
	out, err := normalizeComponents(json.RawMessage(valid))
	if err != nil {
		t.Fatalf("valid select rejected: %v", err)
	}
	for _, want := range []string{`"type":3`, `"placeholder":"選んでください"`, `"min_values":1`, `"max_values":2`, `"description":"最初の選択肢"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("normalized components missing %s: %s", want, out)
		}
	}

	tooLongLabel := strings.Repeat("あ", 101)
	cases := []struct {
		name string
		body string
	}{
		{"placeholder too long", `[{"type":1,"components":[{"type":3,"custom_id":"v","placeholder":"` + strings.Repeat("あ", 151) + `","options":[{"label":"A","value":"0"}]}]}]`},
		{"no options", `[{"type":1,"components":[{"type":3,"custom_id":"v","options":[]}]}]`},
		{"too many options", `[{"type":1,"components":[{"type":3,"custom_id":"v","options":[` + strings.Repeat(`{"label":"A","value":"0"},`, 25) + `{"label":"A","value":"0"}]}]}]`},
		{"label too long", `[{"type":1,"components":[{"type":3,"custom_id":"v","options":[{"label":"` + tooLongLabel + `","value":"0"}]}]}]`},
		{"description too long", `[{"type":1,"components":[{"type":3,"custom_id":"v","options":[{"label":"A","value":"0","description":"` + tooLongLabel + `"}]}]}]`},
		{"value too long", `[{"type":1,"components":[{"type":3,"custom_id":"v","options":[{"label":"A","value":"` + tooLongLabel + `"}]}]}]`},
		{"min exceeds max", `[{"type":1,"components":[{"type":3,"custom_id":"v","min_values":2,"max_values":1,"options":[{"label":"A","value":"0"}]}]}]`},
		{"max out of range", `[{"type":1,"components":[{"type":3,"custom_id":"v","max_values":26,"options":[{"label":"A","value":"0"}]}]}]`},
		{"mixed with button", `[{"type":1,"components":[{"type":3,"custom_id":"v","options":[{"label":"A","value":"0"}]},{"type":2,"style":1,"label":"B","custom_id":"b"}]}]`},
	}
	for _, tc := range cases {
		if _, err := normalizeComponents(json.RawMessage(tc.body)); err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
	}
}

func TestSelectMessageInteractionPayloadAndValidation(t *testing.T) {
	_, mux, srv, d, cookie, token := newBotTestEnv(t)
	ch, err := db.CreateChannel(d, "select", "")
	if err != nil {
		t.Fatal(err)
	}
	ws := dialBotGateway(t, srv, token)
	defer ws.Close()

	// 既存のボタンも同じメッセージに含め、type 2 の挙動が変わらないことを確認する。
	resp, body := botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "choose one",
		"components": []map[string]any{
			{
				"type": 1,
				"components": []map[string]any{
					{
						"type": 3, "custom_id": "v", "placeholder": "Choose", "min_values": 1, "max_values": 2,
						"options": []map[string]any{
							{"label": "Zero", "value": "0", "description": "first"},
							{"label": "One", "value": "1"},
							{"label": "Two", "value": "2"},
						},
					},
				},
			},
			{
				"type": 1,
				"components": []map[string]any{
					{"type": 2, "style": 1, "label": "Ack", "custom_id": "ack"},
				},
			},
		},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post message: %d %s", resp.StatusCode, body)
	}
	readGatewayEvent(t, ws, "MESSAGE_CREATE")
	var posted map[string]any
	if err := json.Unmarshal(body, &posted); err != nil {
		t.Fatal(err)
	}
	m, err := db.GetMessageBySnowflake(d, posted["id"].(string))
	if err != nil || m == nil {
		t.Fatalf("message not found: %v", err)
	}
	if !strings.Contains(m.Components, `"placeholder":"Choose"`) || !strings.Contains(m.Components, `"description":"first"`) {
		t.Fatalf("type 3 component not stored: %s", m.Components)
	}

	interact := func(payload any) (int, map[string]any) {
		t.Helper()
		rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", payload, cookie)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	badCases := []struct {
		name    string
		payload any
		code    string
	}{
		{"unknown component", map[string]any{"custom_id": "missing", "values": []string{"0"}}, "unknown_component"},
		{"empty values", map[string]any{"custom_id": "v", "values": []string{}}, "values_required"},
		{"missing values", map[string]any{"custom_id": "v"}, "values_required"},
		{"value not in options", map[string]any{"custom_id": "v", "values": []string{"9"}}, "invalid_values"},
		{"duplicate values", map[string]any{"custom_id": "v", "values": []string{"0", "0"}}, "invalid_values"},
		{"too many values", map[string]any{"custom_id": "v", "values": []string{"0", "1", "2"}}, "too_many_values"},
	}
	for _, tc := range badCases {
		code, out := interact(tc.payload)
		if code != http.StatusBadRequest || out["error"] != tc.code {
			t.Fatalf("%s: status=%d body=%v, want 400 %s", tc.name, code, out, tc.code)
		}
	}

	// ボタンは従来どおり component_type=2、values なしで届く。
	rec := doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m.ID, 10)+"/interact", map[string]any{"custom_id": "ack"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("button interact: %d %s", rec.Code, rec.Body.String())
	}
	ev := readGatewayEvent(t, ws, "INTERACTION_CREATE")
	idata := ev["d"].(map[string]any)
	data := idata["data"].(map[string]any)
	if data["component_type"] != float64(2) || data["custom_id"] != "ack" {
		t.Fatalf("button interaction data = %v", data)
	}
	if _, has := data["values"]; has {
		t.Fatalf("button interaction unexpectedly has values: %v", data)
	}
	var buttonType int
	var buttonValues string
	if err := d.QueryRow(`SELECT component_type, "values" FROM bot_interactions WHERE id=?`, idata["id"]).Scan(&buttonType, &buttonValues); err != nil {
		t.Fatal(err)
	}
	if buttonType != 2 || buttonValues != "[]" {
		t.Fatalf("button interaction record type=%d values=%q", buttonType, buttonValues)
	}

	// セレクトは values がそのまま Bot へ届き、interaction 記録にも残る。
	code, out := interact(map[string]any{"custom_id": "v", "values": []string{"0", "2"}})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("select interact: status=%d body=%v", code, out)
	}
	ev = readGatewayEvent(t, ws, "INTERACTION_CREATE")
	sdata := ev["d"].(map[string]any)["data"].(map[string]any)
	if sdata["custom_id"] != "v" || sdata["component_type"] != float64(3) {
		t.Fatalf("select interaction data = %v", sdata)
	}
	values, _ := json.Marshal(sdata["values"])
	if string(values) != `["0","2"]` {
		t.Fatalf("select interaction values = %s", values)
	}
	iid := ev["d"].(map[string]any)["id"].(string)
	var compType int
	var storedValues string
	if err := d.QueryRow(`SELECT component_type, "values" FROM bot_interactions WHERE id=?`, iid).Scan(&compType, &storedValues); err != nil {
		t.Fatal(err)
	}
	if compType != 3 || storedValues != `["0","2"]` {
		t.Fatalf("stored select interaction type=%d values=%q", compType, storedValues)
	}

	// min_values に満たない選択も拒否する。
	resp, body = botReq(t, http.MethodPost, "/api/v10/channels/"+ch.ID+"/messages", token, map[string]any{
		"content": "choose two",
		"components": []map[string]any{{
			"type": 1, "components": []map[string]any{
				{"type": 3, "custom_id": "v2", "min_values": 2, "max_values": 2, "options": []map[string]any{
					{"label": "A", "value": "a"}, {"label": "B", "value": "b"},
				}},
			},
		}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post min message: %d %s", resp.StatusCode, body)
	}
	readGatewayEvent(t, ws, "MESSAGE_CREATE")
	_ = json.Unmarshal(body, &posted)
	m2, _ := db.GetMessageBySnowflake(d, posted["id"].(string))
	rec = doJSON(t, mux, http.MethodPost, "/api/messages/"+strconv.FormatInt(m2.ID, 10)+"/interact", map[string]any{"custom_id": "v2", "values": []string{"a"}}, cookie)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "too_few_values") {
		t.Fatalf("too few values: %d %s", rec.Code, rec.Body.String())
	}
}
