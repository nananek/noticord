# discordgo E2E

無改造の Discord Bot ライブラリ [discordgo](https://github.com/bwmarrin/discordgo) を
noticord に接続し、Bot REST・Gateway・interaction の流れが実際に通ることを
確かめる E2E ハーネスです。

## 実行方法

リポジトリのルートで:

```sh
sh e2e/run.sh
```

一時 DB で admin を起動し、オーナーログイン、Bot 作成とトークン発行、
ハーネス実行、後片付けまでを自動で行います。外部の Discord には接続しません。

## 確かめる内容

`e2e-bot`(`e2e/main.go`)が順に実行し、各段を `PASS` / `FAIL` で表示します。

1. Gateway へ接続し、READY を受け取る
2. REST `GET /users/@me`
3. REST `GET /guilds/{id}/channels` でテキストチャンネルを見つける
4. REST `POST /channels/{id}/messages` でボタン付きメッセージを送る
5. オーナーとして管理 API の `/api/messages/{id}/interact` でボタンを押す
6. Gateway で INTERACTION_CREATE(コンポーネント)を受け取る
7. REST の interaction callback(type 4)で応答する
8. REST の followup(`POST /webhooks/{id}/{token}`)を送る
9. 応答と followup がチャンネルに届いたことを REST で確認する

## 実装メモ

- ライブラリ自体には手を入れていません。接続先は discordgo の公開
  エンドポイント変数で noticord に向けます。エンドポイント変数は
  パッケージの初期化時に既定値から組み立てられるため、`EndpointAPI`
  だけでなく `EndpointGuilds`、`EndpointChannels`、`EndpointUsers`、
  `EndpointGateway`、`EndpointGatewayBot`、`EndpointWebhooks` も
  あわせて差し替える必要があります。
- この E2E で見つけてサーバー側を直した互換性の問題が 2 件あります。
  - discordgo は Gateway の URL の末尾にスラッシュを足して接続する
    ため、`/gateway/` でも受け付けるようにしました
  - Identify のトークンは discordgo が `Bot ` 前置き付きで送るため、
    Gateway の認証でも前置きを取り除くようにしました
- ハーネスは本体のモジュールとは分けてあり(`module noticord/e2e`)、
  discordgo への依存はこのディレクトリの中だけに閉じています。
- 質問モーダル(type 9 の応答と type 5 の送信)が入った後は、このハーネスに
  モーダルの表示と送信の確認を追加して、同じ手順で再確認できます。

