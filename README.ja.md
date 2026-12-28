[English](README.md) | **日本語**

# noticord

Discord 互換の Webhook URL を払い出し、届いた通知を **PWA に Web Push** するシングルユーザー専用の軽量アプリ。
各種サービス(Grafana / Uptime Kuma / GitHub / アラートマネージャ 等)の「Discord Webhook」送信先に
noticord の URL を貼るだけで、自分のスマホ/PC に OS 通知が飛びます。embed は Discord 風にレンダリングして履歴表示します。

## Android クライアント(F-Droid)

Android アプリは自前の F-Droid リポジトリで配布しています。
チャンネル一覧に未読・未対応件数のバッジを表示し、設定画面で通知音をオン/オフできます(既定は ON)。
チャンネルを開くと通知を閉じ(`POST /api/channels/{id}/dismiss`)、メッセージを開くと個別に既読に
なります(`POST /api/messages/{id}/read`)。メッセージの長押しメニューから「既読にする」「未読にする」
(`POST /api/messages/{id}/unread`)「削除」(`DELETE /api/messages/{id}`)ができ、チャンネルの長押し
メニューからは既読で未対応でないメッセージを一括削除できます(`POST /api/channels/{id}/archive`)。
チャンネルを一括で既読にする `POST /api/channels/{id}/read` でも通知を閉じます。広い画面では一覧と
本文の間の分割バーをドラッグして高さを変えられ、ダブルタップで既定(半々)に戻ります。FCM は
data-only で送り、アプリ側で表示・取り消しを行います。
詳細は [`client/README.md`](client/README.md) を参照してください。

```
https://nananek.github.io/noticord/fdroid/repo
```

![F-Droid リポジトリ登録用 QR](docs/fdroid-repo-qr.png)

F-Droid の「リポジトリ」画面で QR コードを読み取るか、上の URL を追加してください。
詳しい手順は [`fdroid/README.md`](fdroid/README.md) を参照してください。

## 構成(Tailscale 2ノード / 3サービス)

```
                     tailnet (HTTPS, MagicDNS)
                       │                      │
        noticord ノード ┘                      └ noticord-webhook ノード
   ┌──────────────────────────┐        ┌──────────────────────────────┐
   │ tailscale ──netns── admin│        │ tailscale-webhook            │
   │  PWA / 管理API (TCP)     │        │  Discord 互換 URL            │
   │  受信 (UDS)              │        │  → unix:/run/noticord/ingest.sock
   └────────────┬─────────────┘        └──────────────┬───────────────┘
                │   admin が DB / VAPID / Web Push を専有
                └── /run/noticord/ingest.sock ────────┘
```

- **Tailscale ノードは2つ**。`noticord` が管理画面(PWA・管理 API)を公開し、`noticord-webhook` は
  Discord 互換 Webhook の受信専用です。Webhook は公開インターネットには出さず、tailnet の ACL で
  許可された端末だけが各ノードに到達できます。
- **アプリ間のブリッジネットワークは無し**。admin と tailscale-webhook の唯一の接点は
  **UDS 1本**(`/run/noticord/ingest.sock`)。
- admin の UDS サーバーには受信ルート(`/api/webhooks/*`)しか載っていないため、
  仮に Webhook ノードが乗っ取られても **通知の投函しかできず**、管理 API・履歴・購読情報には到達できません。
- Web Push 送信は egress を持つ admin 側が行うので、Webhook ノードの通信は Tailscale と UDS だけです。
- 自作コンテナ(admin)は `gcr.io/distroless/static:nonroot` で **実体 ~9.5MB(イメージ ~20MB)/ cgo なし / 非 root(uid 65532)**。

| サービス | イメージ | 役割 |
|---|---|---|
| tailscale | `tailscale/tailscale` | admin を tailnet に HTTPS 公開(ノード `noticord`、serve) |
| admin | distroless/static:nonroot(自作) | PWA・管理API・受信・DB・Push |
| tailscale-webhook | `tailscale/tailscale` | tailnet 上の Webhook 受信専用(ノード `noticord-webhook`)。ingest UDS へ中継 |

## 必要なもの

- Docker / Docker Compose
- Tailscale アカウント(管理画面用と Webhook 用の **2ノード**)

## セットアップ

### 1. データ/ソケット用ディレクトリの準備

bind mount するディレクトリを、コンテナ実行ユーザー(distroless nonroot = **uid 65532**)が書けるようにします。

```bash
mkdir -p data run
sudo chown -R 65532:65532 data run
```

### 2. Tailscale 認証キー

[Tailscale admin > Settings > Keys](https://login.tailscale.com/admin/settings/keys) で Auth key を
**2つ**発行します(Reusable / Ephemeral 推奨)。

- `TS_AUTHKEY` … 管理画面ノード(`noticord`)用
- `TS_AUTHKEY_WEBHOOK` … Webhook ノード(`noticord-webhook`)用

tailnet で **HTTPS / MagicDNS** を有効化しておくこと(serve が `${TS_CERT_DOMAIN}` の証明書を使うため)。
タグ付きの認証キーを使う場合は、キー作成時にタグを指定します(例: `tag:noticord-webhook`)。
タグはそのノードに適用される ACL ルールを決めます。

### 3. tailnet ACL(管理画面と Webhook のアクセスを分ける)

ノード単位でアクセスを分け、管理画面ノードへは自分の端末だけ、Webhook ノードへは送信元の端末だけを
許可する方針にします(既定で拒否されるため、それ以外の端末はどちらにも届きません)。ポリシー例:

```json
{
  "tagOwners": {
    "tag:noticord-sender": ["autogroup:admin"]
  },
  "acls": [
    // 管理画面(noticord): 自分の端末だけ
    { "action": "accept", "src": ["you@example.com"], "dst": ["noticord:443"] },
    // Webhook ノード(noticord-webhook): 送信元タグを持つ端末だけ
    { "action": "accept", "src": ["tag:noticord-sender"], "dst": ["noticord-webhook:443"] }
  ]
}
```

ユーザー名やタグは自分の tailnet に合わせて調整してください。Webhook を送る端末も tailnet 内に
いる必要があり、外部 SaaS からは `noticord-webhook` へ送信できません。

### 4. .env

```bash
cp .env.example .env
$EDITOR .env
```

| 変数 | 説明 |
|---|---|
| `TS_AUTHKEY` | 管理画面ノード(`noticord`)用 Tailscale Auth key |
| `TS_AUTHKEY_WEBHOOK` | Webhook ノード(`noticord-webhook`)用 Tailscale Auth key |
| `NOTICORD_PUBLIC_URL` | Webhook ノードのベース URL(例 `https://noticord-webhook.<your-tailnet>.ts.net`)。管理画面の Webhook URL 表示に使用 |
| `NOTICORD_ADMIN_USERNAME` | 管理画面のログインユーザー名(必須) |
| `NOTICORD_ADMIN_PASSWORD_HASH` | 管理画面パスワードの Argon2id PHC ハッシュ(必須)。単一引用符で囲む |
| `NOTICORD_ORIGIN` | パスキー用の管理画面ノードの HTTPS オリジン(例 `https://noticord.<your-tailnet>.ts.net`)。未設定または不正ならパスキーは無効 |
| `NOTICORD_RP_ID` | 任意。WebAuthn の RP ID。通常は `NOTICORD_ORIGIN` のホスト名から決まる |
| `NOTICORD_VAPID_SUBJECT` | VAPID 連絡先(`mailto:you@example.com`) |
| `NOTICORD_FCM_ENABLED` | `1` で Android アプリへの通知を Firebase Cloud Messaging でも送ります。未設定なら無効です |
| `NOTICORD_FCM_CREDENTIALS_FILE` | コンテナ内の Firebase サービスアカウント JSON のパス(FCM 有効時は必須)。ファイルはマウントし、中身を環境変数へ書かないこと |
| `NOTICORD_FCM_PROJECT_ID` | 任意の Firebase プロジェクト上書き。未設定なら JSON の `project_id` を使います |
| `NOTICORD_LANG` | UI 言語。`en` または `ja`(未設定・未知の値は `en`)。admin コンテナにも渡される |

#### パスワードハッシュの生成

平文パスワードと認証なしモードは使えません。次のどちらかで Argon2id PHC ハッシュを生成し、出力された1行を `.env` に貼り付けます。

```bash
docker compose run --rm admin hash-password
# または
go run ./cmd/admin hash-password
```

出力は `NOTICORD_ADMIN_PASSWORD_HASH='$argon2id$...'` の形です。PHC に含まれる `$` が compose の変数展開で壊れないよう、単一引用符は外さないでください。

#### 旧 `NOTICORD_ADMIN_PASSWORD` からの移行

旧 `NOTICORD_ADMIN_PASSWORD`(平文)と認証なしモードは廃止しました。`.env` に旧変数が残っていると admin は起動を止め、移行方法を出力します。

1. `.env` に `NOTICORD_ADMIN_USERNAME` と `NOTICORD_ADMIN_PASSWORD_HASH` を設定する
2. `.env` から `NOTICORD_ADMIN_PASSWORD` を削除する
3. パスキーを使う場合は `NOTICORD_ORIGIN` も設定する
4. `docker compose up -d --build` で起動し直す

#### cloudflared 構成からの移行

1. Tailscale の認証キーをもう1つ発行し、`.env` に `TS_AUTHKEY_WEBHOOK` を追加する
2. `NOTICORD_PUBLIC_URL` を新しい Webhook ノードの URL(`https://noticord-webhook.<your-tailnet>.ts.net`)へ変更する
3. cloudflared を使わない場合は、`.env` から `TUNNEL_TOKEN` を削除してよい。並立させたい場合は残したまま、手順4の起動に `--profile cloudflared` を付ける
4. 送信元サービスに設定している Webhook の送信先 URL を新しいホストへ更新し、`docker compose up -d --build` で起動し直す。既存のトークンはそのまま使える

#### cloudflared との並立(任意)

既定の構成では Webhook は tailnet 内からだけ受け付けます。公開 URL からも受けたい場合は、cloudflared を並立できます。`.env` に `TUNNEL_TOKEN` を設定し、Zero Trust ダッシュボードで Public Hostname の Type を「Unix Socket」、URL を `/run/noticord/ingest.sock` に設定したうえで、次のように起動します。

```bash
docker compose --profile cloudflared up -d --build
```

cloudflared は profile を付けたときだけ起動します。tailnet 経由と公開 URL 経由のどちらから届いても、同じ ingest UDS で受け付けます。管理画面は公開されません。

#### パスキーの登録

1. 管理画面にユーザー名とパスワードでログインする
2. サイドバー下部の「設定」を開き、「セキュリティ」タブを表示する
3. 現在のパスワードと任意の名前を入力し、「パスキーを追加」を押す
4. ブラウザの指示に従って端末のパスキーを作成する

登録したパスキーは、ログイン画面の「パスキーでログイン」ボタン、またはユーザー名欄の autofill から使えます。設定モーダルのセキュリティタブで名前を変更でき、削除には現在のパスワードが必要です。`NOTICORD_ORIGIN` を設定していないときはパスキーが無効になり、セキュリティタブに設定が必要な旨が表示されます。

### 5. 起動

```bash
docker compose up -d --build
```

- 管理画面: tailnet 上の `https://noticord.<your-tailnet>.ts.net/`(MagicDNS 名は `tailscale status` で確認)
- Webhook URL: `https://noticord-webhook.<your-tailnet>.ts.net/api/webhooks/<id>/<token>`(管理画面の「Webhook URL」で発行 → コピーして各サービスへ)。送信元の端末も tailnet 内にいる必要があり、外部 SaaS からは Webhook ノードへ送信できない

## 使い方

1. tailnet 経由で管理画面を開き、ユーザー名とパスワード(またはパスキー)でログインして、**ホーム画面に追加**で PWA 化する。
2. サイドバー下部の **設定** を開き、**通知** タブで **「通知を有効化」**を押して通知を許可する。複数デバイスで有効化すれば全部に届きます。同じタブからテスト通知の送信や、通知音のオン/オフ切り替えができます。
3. 「URL を発行」で Discord 互換 URL を作成し、送信元サービスの Discord Webhook 先に貼り付ける。
4. 届いた通知は OS 通知とメールボックス形式の履歴に表示されます。一覧は **未対応 → 未読 → その他** の
   順(各グループ内は新しい順)に並び、行を開くと本文を表示して個別に既読になります。広い画面では
   上に一覧・下に本文、スマホ幅では一覧と本文を切り替えます。未対応は Bot の interactive な
   components 付き投稿に付き、Bot が編集すると解除されます。チャンネルを開くとそのチャンネルの
   通知(Android の FCM 通知を含む)が閉じます。embed(title / description / fields / image / footer /
   色 / 簡易 Markdown)を整形表示します。
   - 一覧の行を右クリック/長押しすると「既読にする」「未読にする」「削除」のメニューが開きます
     (キーボードからは ContextMenu または Shift+F10 でも開け、Esc/外側クリックで閉じます)。
     削除は確認後に行い、選択中のメッセージを消した場合は隣へ移動します。
   - チャンネルの右クリック/長押しメニューの「既読を一括削除」は、既読で未対応でないメッセージだけを
     物理削除します(`POST /api/channels/{id}/archive`。添付も削除。取り消し不可)。開いている画面には
     SSE で一括削除が通知され、残りの未読・未対応メッセージだけが表示されます。
   - 幅 760px 以上の画面では一覧と本文の間の分割バーをドラッグして高さを変更でき、ダブルクリックで
     既定(半々)に戻ります。上下キーでも調整でき、高さはブラウザに保存されます。
5. パスキー・連携済み端末・Bot の管理、ログアウトは設定モーダルの各タブから行えます。Bot は **Bot** タブで名前を付けて複数作成でき、名前変更・トークン再発行・削除ができます。トークンの平文は作成時と再発行時に一度だけ表示されます。

### Discord 互換について

`POST /api/webhooks/{id}/{token}` で以下を受けます:

- `application/json`(`content`, `username`, `avatar_url`, `embeds[]`)
- `application/x-www-form-urlencoded` / `multipart/form-data` の `payload_json`
- multipart の `files[n]` による画像(`image/jpeg` / `image/png` / `image/gif` / `image/webp`、リクエスト全体で 10 MiB まで)
- `?wait=true`(メッセージオブジェクトを返却。既定は `204 No Content`)

embed は `title / description / url / color / author / fields[] / image / thumbnail / footer / timestamp` を保持。
OS 通知はプレーンテキストのため要約し、履歴ビューでフル装飾します(簡易 Markdown: `**太字**` `*斜体*` `__下線__` `~~取消~~` `` `コード` `` `[text](url)`)。

動作確認(Webhook ノードへ到達できる tailnet 内の端末から):

```bash
curl -X POST "$NOTICORD_PUBLIC_URL/api/webhooks/<id>/<token>" \
  -H 'Content-Type: application/json' \
  -d '{"username":"test","embeds":[{"title":"hello","description":"**bold** and `code`","color":5814783}]}'
```

画像だけの投稿も可能です。`payload_json` と一意な `files[n]` を使います(`n` は 0〜2147483647 の整数)。任意の `attachments` 配列で説明を付けられます。この範囲は保存済み添付に返す snowflake 形式 ID と分離されるため、PATCH で既存画像を残したまま任意の有効な `files[n]` を追加できます。画像は SQLite の履歴へ保存され、ログイン済みの管理画面内だけで表示されます(Webhook 側は画像バイトを配信しません)。

```bash
curl -X POST "$WEBHOOK_URL?wait=true" \
  -F 'payload_json={"embeds":[{"image":{"url":"attachment://graph.png"}}],"attachments":[{"id":0,"filename":"graph.png","description":"日次グラフ"}]}' \
  -F 'files[0]=@graph.png;type=image/png'
```

### Bot のメッセージコンポーネント(ボタンと文字列セレクト)

Discord 互換 Bot API (`/api/v10/channels/{channel_id}/messages`) で投稿するメッセージは、アクション行
(`type: 1`) にボタン (`type: 2`) と文字列セレクトメニュー (`type: 3`) を含められます。保存した
components は REST API の応答と Gateway の `MESSAGE_CREATE` / `MESSAGE_UPDATE` にそのまま含まれます。

文字列セレクトメニューは `custom_id` / `placeholder` / `min_values` / `max_values` /
`options[{label, value, description}]` を受け付けます。検証は Discord の上限に従い、placeholder は
150 ルーン、options は 1〜25 件、option の label / value は空でなく各 100 ルーン以下、description は
100 ルーン以下、`min_values` は 0〜25、`max_values` は 1〜25、`min_values <= max_values`(両方の既定は 1)
です。セレクトメニューはアクション行に単独で配置する必要があります。

Web PWA と Flutter クライアントの両方がボタンと文字列セレクトを描画します。単一選択は選択した時点で
即送信し、`max_values > 1` の場合は複数選んで送信ボタンでまとめて送信できます。ボタンの既存動作は
変えません。interactive な components を含む Bot 投稿は「未対応」として一覧の先頭に表示され、
Bot がそのメッセージを編集すると未対応が解除されます。

PWA と Flutter クライアントは `POST /api/messages/{id}/interact` を使います。

- ボタン: `{"custom_id":"..."}`(`values` は付与しません)
- 文字列セレクト: `{"custom_id":"...","values":["0","2"]}`。サーバーは対象メッセージに
  `custom_id` が一致する type 3 があること、values が options の value に含まれること、重複がなく
  個数が `min_values`〜`max_values` に収まることを検証し、不正な場合は `400` と機械可読な `error` を
  返します。空選択も拒否します。
- Bot には文字列セレクトの場合 `INTERACTION_CREATE`(`type: 3`) の
  `data.component_type: 3` と `data.values: [...]` が届きます。ボタンは従来どおり
  `data.component_type: 2` で `values` を含みません。interaction 記録には `component_type` と
  選択した values を永続化します。

option の value は Bot が決める任意の文字列です。たとえば通知カードの Bot が `custom_id` の action を
`v` にし、0 始まりの位置番号(`"0"`, `"1"`, ...)を value にすると、選択した位置番号を `values` で
受け取れます。

### Misskey の Webhook

Misskey のユーザー Webhook(設定 > Webhook)を、中継を挟まず `<発行した WEBHOOK_URL>/misskey` に直接向けられます。
認証は Discord 互換エンドポイントと同じ id/token(Misskey 側の `X-Misskey-Hook-Secret` は検証しません)。
対応イベント: `mention` / `reply` / `renote` / `note` / `follow` / `followed` / `unfollow`。それぞれ 1 embed
に変換します(author = 投稿者/相手ユーザーのアバター・プロフィールリンク、title = イベント名、url = ノートの
パーマリンク)。未対応の type は `400` を返すので、黙って消えずに Misskey 側の配信ログにエラーとして残ります。

```bash
curl -X POST "$WEBHOOK_URL/misskey" \
  -H 'Content-Type: application/json' \
  -d '{"server":"https://misskey.example","type":"mention","createdAt":1700000000000,"body":{"note":{"id":"abc","text":"@you hi","createdAt":"2023-11-14T22:13:20.000Z","user":{"username":"alice","name":"Alice"}}}}'
```

### アプリ連携(アプリ認証とデバイストークン)

アプリ(カスタムスキーム `noticord://auth` に戻れるクライアント)は、ブラウザでログインして
デバイストークンを受け取れます。

1. アプリは `GET /app-auth?redirect_uri=noticord://auth&state=<文字列>` を開く。未ログインなら
   ログイン画面(パスワード / パスキー)へ誘導され、ログイン後にこの流れへ戻る。
2. ログイン済みなら `noticord://auth?code=<コード>&state=<元の state>` へ 302 で戻る。
   `redirect_uri` は `noticord://auth` のみ許可します。コードは1回限り・有効期限5分で、
   DB にはハッシュだけを保存します。
3. アプリは `POST /api/app-auth/exchange` へ `{"code":"...","device_name":"..."}` を送り、
   `{"token":"...","device_id":"..."}` を受け取る。`device_name` は任意で、端末一覧の表示に使います。
   トークンはこの応答で一度だけ返り、DB にはハッシュだけを保存します。期限切れ・使用済み・不正な
   コードは `400` と `{"error":"invalid_code"}` を返します。

以降は `Authorization: Bearer <デバイストークン>` で管理 API(`/api/...`、SSE の `/api/events` を含む)を
セッションと同じ権限で呼べます。Bearer 認証は Cookie を使わないため CSRF 検査(Origin / Sec-Fetch-Site)の
対象外です。Bot API の `Bot <token>`(`/api/v10`)とは別物で、混用できません。

連携済みの端末は設定モーダルの「端末」タブで一覧(端末名・発行日時・最終利用日時)と失効ができます。
失効したトークンは即座に使えなくなります。最終利用日時は認証のたびに更新しますが、
書き込みを抑えるため1時間以上空いたときだけ更新します。

### メッセージの編集・削除(Discord 互換)

Discord の Webhook と同じく、`?wait=true` で受け取った `id`(message_id)を使って後から編集・削除できます。
URL は発行された Webhook URL に `/messages/<message_id>` を付けるだけです。

```bash
# 送信して message_id を取得
MID=$(curl -s -X POST "$WEBHOOK_URL?wait=true" \
  -H 'Content-Type: application/json' \
  -d '{"content":"処理中…"}' | jq -r .id)

# 編集(本文・embed を差し替え。通知は再送されません)
curl -X PATCH "$WEBHOOK_URL/messages/$MID" \
  -H 'Content-Type: application/json' \
  -d '{"content":"✅ 完了しました"}'

# 取得 / 削除
curl "$WEBHOOK_URL/messages/$MID"
curl -X DELETE "$WEBHOOK_URL/messages/$MID"
```

- `PATCH` … `content` / `embeds` と添付を全置換。既存画像を残すには応答の attachment `id` を `attachments` に含め、画像追加には `files[n]` を指定します。`attachments` を省略すると既存画像は削除されます。`username` / `avatar_url` は指定時のみ更新。`200` でメッセージを返却。
- `GET` … メッセージオブジェクトを返却。
- `DELETE` … `204 No Content`。
- 編集・削除は開いている画面に **SSE でその場反映**(編集は再通知なし、Discord と同じ)。
- 他の Webhook が送ったメッセージは編集・削除できません(`404 Unknown Message`)。

## 運用メモ

- **データ**: 受理した画像バイト、セッション、パスキーを含め、すべて `./data/noticord.db`(SQLite, WAL)。バックアップはこのファイルを退避するだけです。画像分だけ履歴保持時の DB サイズは増えます。
- **ログインとパスキー**: 環境変数に置くのは Argon2id PHC ハッシュだけで、パスワードの平文は保存しません。セッション、パスキー、WebAuthn の ceremony は DB に保存します。パスキーを使うには `NOTICORD_ORIGIN`(HTTPS のオリジン)と、ブラウザで HTTPS にアクセスできることが必要です。未設定でもパスワードログインは使えます。
- **履歴保持**: 既定で最新 1000 件(`internal/config` の `KeepMessages`)。
- **VAPID 鍵**: admin 初回起動時に生成し DB に保存。鍵を失うと既存購読は無効化されるため、`./data` は保持すること。
- **UI 言語**: `NOTICORD_LANG` で `en` / `ja` を選択(既定 `en`)。サーバー起動時に決まり、`/api/me` 経由で PWA に渡されます。
- **外向き通信**: admin は公開インターネット上のアドレスにしか接続しません。loopback・private・link-local・
  tailnet(`100.64.0.0/10`)宛は接続の時点で拒否し(DNS を細工しても回避できません)、リダイレクトは追従せず、
  プロキシ環境変数も無視します。
  - *Web Push*: `/api/subscribe` が受け付けるのは、ホスト名(IP リテラル不可)の 443 番の `https://` endpoint のみ。
    送信は 1 件ごとに 10 秒で打ち切り、全端末へ並列に送るため、応答しない endpoint が 1 つあっても
    Webhook の応答や他の端末への通知は止まりません。
  - *画像*: PWA は外部画像を自分では読み込みません(CSP `img-src 'self' data:`)。`avatar_url` と embed の画像
    (`image` / `thumbnail` / `author.icon_url` / `footer.icon_url`)は、admin が署名付きの `/api/media`
    プロキシ(PNG / JPEG / GIF / WebP、8 MiB まで)で取得して中継します。そのため private / tailnet 上の
    ホストにある画像は表示されません(avatar はイニシャル表示になります)。
- **iOS**: PWA をホーム画面に追加した状態でのみ Web Push が有効(iOS 16.4+)。
- **アイコン**: `web/static/icon.svg`。PNG にしたい場合は差し替えて `web/static/manifest.json` を更新。

## 開発

```bash
# パスワードハッシュを生成してから、必要な設定を環境変数に渡す。
go run ./cmd/admin hash-password
export NOTICORD_ADMIN_USERNAME=admin
export NOTICORD_ADMIN_PASSWORD_HASH='$argon2id$...'
export NOTICORD_LISTEN=127.0.0.1:8080
# ローカル開発でパスキーを試すときは NOTICORD_ORIGIN=http://localhost:8080 を設定する。
go run ./cmd/admin
docker build -f Dockerfile.admin -t noticord-admin .
```

ディレクトリ:

```
cmd/admin          中核プロセス(PWA配信+管理API+UDS受信)
internal/db        SQLite(modernc, 純Go)・トークン/購読/履歴/VAPID
internal/ingest    Discord互換受信ハンドラ(UDSサーバーに搭載)
internal/discord   embed を含むペイロード解釈
internal/push      Web Push(VAPID)送信
internal/egress    外向き通信のガード(公開アドレスのみ・リダイレクト不追従・時間制限)
internal/config    環境変数
web/static         PWA(index.html / app.js / sw.js / manifest / icon)
```

UI 文言は `web/static/app.js` 冒頭の `I18N`(`en` / `ja`)に集約。HTML 側は `data-i18n` / `data-i18n-ph` / `data-i18n-title` 属性で対象を指定し、起動時に差し替えます。
