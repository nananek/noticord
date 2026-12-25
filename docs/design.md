# 通知カード文字列セレクトメニュー (type 3) 設計

## 目的

quagent PR #226 の通知カードは、文字列セレクトメニュー (Discord component type 3) を使う。
Bot は `custom_id` の action を `v` とし、選択肢の `value` に 0 始まりの位置番号 (`"0"`, `"1"`, ...)
を入れる。ユーザーが選ぶと `INTERACTION_CREATE` の `data.values` に位置番号が届き、Bot が該当する
アクションを実行する。

noticord の backend (admin API / Bot API / Gateway)、Web PWA、Flutter クライアントの 3 層で、
type 3 の保存・配信・描画・送信を揃える。既存のボタン (type 2) の動作は変えない。

## Backend

### コンポーネントの保存と検証

`POST/PATCH /api/v10/channels/{channel_id}/messages` の `components` を `normalizeComponents` で検証して
保存する。`components` は最大 5 個のアクション行 (type 1) で、各行は 1〜5 個のコンポーネントを持つ。

type 3 は以下のフィールドを保持する。

- `custom_id`: 必須、100 バイト以下
- `placeholder`: 任意、150 ルーン以下
- `min_values`: 任意、0〜25 (既定 1)
- `max_values`: 任意、1〜25 (既定 1)、`min_values <= max_values`
- `options`: 1〜25 件。各要素は `label` (必須・非空・100 ルーン以下)、
  `value` (必須・非空・100 ルーン以下)、`description` (任意・100 ルーン以下)

Discord と同じく、type 3 を含むアクション行は type 3 単独でなければならない。未知のコンポーネント種別や
上限超過は既存の `writeDiscordValidation` (400 / code 50035) で拒否する。保存形式は入力の JSON を
そのまま残すため、placeholder や options の description を含めて REST と Gateway に配信される。

### Interaction API

`POST /api/messages/{id}/interact` のリクエストボディを拡張する。

- ボタン (type 2): `{"custom_id": "..."}`。従来どおり。`values` は参照しない。
- 文字列セレクト (type 3): `{"custom_id": "...", "values": ["0", "2"]}`。

サーバーは保存済みメッセージの components から `custom_id` が一致するコンポーネントを引き、次を検証する。

1. 対象メッセージに一致する `custom_id` の type 3 があること (`unknown_component`)
2. `values` が空でないこと (`values_required`)
3. 個数が `min_values`〜`max_values` の範囲内であること (`too_few_values` / `too_many_values`)。
   空選択は `min_values=0` でも拒否する。
4. 各 value が options の value に含まれ、重複がないこと (`invalid_values`)

いずれも 400 と `{"error": "<code>"}` を返す。Bot が接続していない場合の 503 (`bot_not_connected`) と、
接続時に interaction を作成して配送できない場合に記録を残さない挙動は従来と同じ。

### Interaction の永続化と Gateway ペイロード

`bot_interactions` テーブルに `component_type` (既定 2) と `"values"` (JSON 配列、既定 `[]`) を追加する。
既存 DB には `migrate` で列を追加する。

Bot に届く `INTERACTION_CREATE` (type 3: MESSAGE_COMPONENT) の `data` は以下になる。

- type 2: `{"custom_id": "...", "component_type": 2}`
- type 3: `{"custom_id": "...", "component_type": 3, "values": ["0", "2"]}`

モーダル送信 (MODAL_SUBMIT) の payload は従来どおり `data.custom_id` と `data.components` を持つ。

## Web PWA

`web/static/app.js` の `renderComponents` が type 3 を描画する。

- placeholder を表示し、options は label と description (`label — description`) を選択肢に表示する。
- `max_values <= 1` の単一選択は `<select>` の選択変更で即座に `{custom_id, values:[value]}` を送る。
- `max_values > 1` の複数選択は `<select multiple>` と送信ボタンを表示し、選択数が
  `max(1, min_values)`〜`max_values` の範囲のときだけ送信できる。
- 送信中はコントロールを無効化し、成功後は更新が届くまで無効のままにして二重送信を防ぐ。
  失敗時は再試行できるよう有効へ戻す。
- 既存のボタンは同じ `POST /api/messages/{id}/interact` を使い、`values` を付けない。

## Flutter クライアント

- `ComponentItem` に `placeholder` / `minValues` / `maxValues` / `options` (`ComponentOption`:
  `label` / `value` / `description`) を追加する。未指定の `min_values` / `max_values` は 1。
- `ComponentButtons` が type 3 を描画する。単一選択は `DropdownButtonFormField` で選択時に即送信し、
  複数選択は `CheckboxListTile` の一覧と送信ボタンを表示する。選択数が範囲外のときと送信中は送信不可。
- `ApiClient.interact(messageId, customId, [values])` は values がある場合だけ JSON に `values` を含める。
  `ChatController.interact` と UI コールバックも values を受け渡す。
- ボタンは空の values で従来どおり動作する。

## テスト

- Go: type 3 の保存・上限検証、interact の入力検証、Gateway payload と DB 永続化 (ボタン回帰を含む)。
- Flutter: `ComponentItem` のパース、単一/複数セレクトの描画と送信、多重送信防止、API リクエストボディ。
- Web E2E: `renderMessage` で type 3 を描画し、単一/複数セレクトの送信内容と二重送信防止を確認する。
