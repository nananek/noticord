# noticord client

noticord のクライアントアプリです。対象プラットフォームは **Android** と
**Linux デスクトップ** です(Flutter 3.50.3 / Dart 3.14.3 で開発)。

セルフホスト前提で、接続先サーバーの URL はユーザーが自分で入力します。
見た目は PWA (`web/static/index.html`) に合わせ、白・ベージュ基調と深緑アクセント、
本文 16px 相当のタイポグラフィを使います。

## 機能

- 初回画面: 接続先 URL の入力と保存、ログイン開始(システムブラウザを開く)。保存した URL は次回起動時やログアウト後も引き継がれます
- ログイン: `noticord://auth` のディープリンクを受け、state を検証してコードを交換
- デバイストークンは `flutter_secure_storage` に保存(平文ファイルには置かない)
- チャンネル一覧(グループで分類、折りたたみ、未読 + 未対応バッジ、ミュート表示)。
  未読バッジは `channel.badge` が ON のチャンネルに表示し、未対応がある場合は色で区別します。
  折りたたみ中のグループ見出しには配下の未読 + 未対応件数を合算して表示します
- メールボックス形式のメッセージ一覧(未対応 → 未読 → その他の順、各グループ内は新しい順)。
  行には未対応/未読の表示、送信者、時刻、本文または embed のプレビューを出し、選択中はハイライトします。
  広い画面は一覧と本文を上下に表示し、狭い画面は一覧から詳細ページへ遷移します
- 一覧行の長押しメニュー: 「既読にする」(`POST /api/messages/{id}/read`)、「未読にする」
  (`POST /api/messages/{id}/unread`)、「削除」(`DELETE /api/messages/{id}`、確認ダイアログ付き)。
  削除時に選択中のメッセージなら隣へ移動します
- チャンネルの長押しメニュー: 「既読を一括削除」(`POST /api/channels/{id}/archive`、確認ダイアログ付き)。
  既読で未対応でないメッセージだけを物理削除し、削除件数を通知します
- 幅 760px 以上の広い画面では一覧と本文の間にドラッグ可能な分割バーを表示し、ダブルタップで
  既定(半々)に戻します。狭い画面では表示しません
- メッセージ詳細(本文、embed、添付、時刻、編集済み表示、前/次メッセージ移動)。
  未読メッセージを選択すると `POST /api/messages/{id}/read` で既読にします
- 本文の既存描画(`MessageTile`)を再利用し、ボタン components の表示と押下
  (`POST /api/messages/{id}/interact`、body は `{"custom_id": "..."}`)、質問モーダルにも対応します
- リアルタイム更新: `GET /api/events` への SSE 接続(Bearer 認証、指数バックオフで自動再接続)
- 新着メッセージの通知(前面では SSE のローカル通知、背面・終了時は FCM)。
  FCM は data-only で送り、バックグラウンドハンドラがローカル通知として表示します
- 通知音の ON/OFF(設定画面、既定は ON)。通知の表示 ON/OFF とは独立して切り替えます
- チャンネルを開くと、メッセージを既読にせずにそのチャンネルの通知を閉じます。
  `POST /api/channels/{id}/dismiss` でサーバー側の表示中通知管理もクリアし、登録端末へ
  FCM の dismiss を送ります。チャンネル内の未読を一括で既読にするのは
  `POST /api/channels/{id}/read` です
- Android の SSE はアプリが前面にある間だけ接続し、背面では切断する

## サーバーとの契約

認証はサーバー側と合意済みの app-auth 契約に従います。

1. ログイン開始: システムブラウザで
   `{base}/app-auth?redirect_uri=noticord://auth&state=<ランダム>` を開く
2. コールバック: `noticord://auth?code=<1回限りコード>&state=<state>` を受け、state を検証
3. コード交換: `POST {base}/api/app-auth/exchange` に `{"code": "..."}` を送り、
   `{"token": "...", "device_id": "..."}` を受け取る
4. 以後の API は `Authorization: Bearer <デバイストークン>` で呼ぶ
5. ログアウトは端末側のトークン破棄。失効はサーバーのセキュリティ画面で行う

参照する API は `web/static/app.js` と `cmd/admin` の実装に合わせています。

| 用途 | リクエスト |
| --- | --- |
| チャンネル一覧 | `GET /api/channels` |
| グループ一覧 | `GET /api/groups` |
| グループ折りたたみ | `PATCH /api/groups/{id}` (`{"collapsed": bool}`) |
| メッセージ一覧 | `GET /api/channels/{id}/messages?limit=500` |
| メッセージ既読 | `POST /api/messages/{id}/read` (`{"ok": true}`) |
| メッセージ未読 | `POST /api/messages/{id}/unread` (`{"ok": true}`、冪等) |
| メッセージ削除 | `DELETE /api/messages/{id}` (`{"ok": true}`) |
| ボタン押下 | `POST /api/messages/{id}/interact` (`{"custom_id": "..."}`) |
| チャンネル既読 | `POST /api/channels/{id}/read` (204、未読を一括既読にし、FCM 通知も dismiss) |
| チャンネル既読一括削除 | `POST /api/channels/{id}/archive` (`{"deleted": N}`、既読かつ未対応でないメッセージを物理削除) |
| チャンネル通知消去 | `POST /api/channels/{id}/dismiss` (204、既読状態は変えず FCM 通知のみ dismiss) |
| リアルタイム更新 | `GET /api/events` (SSE) |
| コード交換 | `POST /api/app-auth/exchange` (`{"code": "..."}`) |

SSE は `data: {"type": "message"|"update"|"delete"|"read"|"modal", "channel_id": "...", "data": ...}`
形式で、接続直後に `event: ready` と keepalive コメント行が届きます。`read` は
`{"id": "...", "unread": bool}` または一括既読の `{"all": true}` を持ち、`unread: true` なら未読へ戻します。
`delete` は単体削除の `{"id": "..."}` のほか、一括削除の `{"bulk": true}` を持ち、該当チャンネルを
表示中なら再取得して残りのメッセージだけを表示します。いずれもサイドバーと一覧の未読表示を更新します。

## 通知と接続維持

- 通知は、アプリが前面にあるときは SSE の `message` イベントでローカル通知を
  表示し(`flutter_local_notifications`)、背面・終了時は FCM の data-only メッセージを
  バックグラウンドハンドラが同じローカル通知チャンネルへ表示します。通知 ID は
  チャンネルごとに固定なので、新しい通知は同じチャンネルの前の通知を置き換え、
  既読時の dismiss でも同じ ID を閉じられます。FCM 登録時は `data_only: true` を送り、
  サーバーは対応端末に data-only、旧バージョンの端末には従来の通知ペイロードを送ります。
- 通知音は設定画面の「通知音」スイッチでオン/オフでき、既定は ON です。値は
  通知の ON/OFF と同じセキュアストレージに保存し、バックグラウンド表示にも反映します。
  Android では通常/消音チャンネルを切り替えます。Linux ではオンのとき
  freedesktop の `sound-name` ヒント (`message-new-instant`) を付け、オフのときは
  `suppress-sound` を付けます。実際の再生は通知サーバー側の設定に依存するため、
  SwayNC では `scripts` で `$SWAYNC_SOUND_NAME` を再生する設定が必要です。
- SSE は前面にいるときだけ接続します。背面へ移ると購読を取り消して接続を
  閉じ、前面へ戻るとチャンネルと表示中チャンネルのメッセージを取り直して
  から再購読します。フォアグラウンドサービスによる接続維持は行いません。
- `AndroidManifest.xml` に `POST_NOTIFICATIONS`、`INTERNET` を宣言しています。
- 再接続は指数バックオフ(初期 1 秒、倍々、上限 30 秒)で行い、401 のときは
  再接続せずログイン画面へ戻します。

## ディープリンクの登録

### Android

`android/app/src/main/AndroidManifest.xml` の MainActivity に
`noticord://auth` の intent-filter を定義済みです。追加の設定は不要です。

### Linux

Linux では `.desktop` ファイルでカスタムスキームを関連付けます。
`linux/work.chromoly.noticord.desktop` を同梱しているので、ビルド後に配置してください。

```bash
install -Dm644 linux/work.chromoly.noticord.desktop \
  ~/.local/share/applications/work.chromoly.noticord.desktop
xdg-mime default work.chromoly.noticord.desktop x-scheme-handler/noticord
```

`Exec=` はビルドしたバイナリの絶対パスに書き換えてください。詳細は
[`linux/README.md`](linux/README.md) を参照してください。

## 開発

```bash
cd client
flutter pub get
flutter analyze
flutter test
```

デバッグ実行:

```bash
flutter run -d linux
# Android 実機/エミュレータ
flutter run -d android
```

デバッグ APK:

```bash
flutter build apk --debug
```

Linux ビルドには clang、cmake、ninja、pkg-config、GTK3 開発ヘッダ
(libgtk-3-dev)と、`flutter_secure_storage` 用の libsecret 開発ヘッダ
(libsecret-1-dev)が必要です。

```bash
flutter build linux --release
```

## リリース署名と配布(CI 前提)

Android の release APK は GitHub Actions 上で署名・配布する前提です。
署名情報は `android/key.properties` 経由で Gradle に渡します。

```properties
storeFile=release.jks
storePassword=...
keyAlias=...
keyPassword=...
```

`.github/workflows/fdroid.yml` が tag `v*` の push で起動し、次の Repository
secrets から `client/android/key.properties` と `client/android/release.jks`
を生成します(elaws-viewer と同じ secret 名)。

| secret | 内容 |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | アプリ署名 keystore の base64 |
| `ANDROID_KEYSTORE_PASSWORD` | keystore のパスワード |
| `ANDROID_KEY_ALIAS` | アプリ署名 key alias |
| `ANDROID_KEY_PASSWORD` | key のパスワード |
| `FDROID_KEYSTORE_BASE64` | F-Droid index 署名 keystore の base64 |
| `FDROID_KEYSTORE_PASSWORD` | index keystore のパスワード |
| `FDROID_KEY_ALIAS` | index key alias |
| `FDROID_KEY_PASSWORD` | index key のパスワード |

- `android/key.properties` が無いローカル環境では、release ビルドは debug 鍵へ
  フォールバックせず未署名 APK になります。release ビルドは `key.properties` を
  用意するか、CI で実行してください。
- `android/key.properties`、`*.jks` はコミットしません。
- バージョンはタグから `VERSION_NAME`(先頭の `v` を除く)、
  `GITHUB_RUN_NUMBER` を `VERSION_CODE` として
  `flutter build apk --release --build-name --build-number` に渡します。
- application_id は `work.chromoly.noticord` です。

F-Droid リポジトリの構築と配布手順は [`../fdroid/README.md`](../fdroid/README.md)
を参照してください。

## ディレクトリ構成

```
client/
├── android/                 Android プロジェクト(署名・Manifest・Kotlin サービス)
├── linux/                   Linux デスクトッププロジェクト(runner, desktop ファイル)
├── lib/
│   ├── main.dart            依存の組み立て
│   └── src/
│       ├── api/             API クライアントと例外
│       ├── auth/            app-auth ログインとセキュアストレージ
│       ├── chat/            チャンネル/メッセージ状態と SSE 反映
│       ├── models/          API モデル(embed / components の JSON 解析)
│       ├── notifications/   ローカル通知
│       ├── platform/        外部ブラウザ・フォアグラウンドサービス
│       ├── realtime/        SSE パーサーと再接続クライアント
│       ├── ui/              画面(接続、チャンネル一覧、メールボックス一覧・本文)
│       ├── app.dart         MaterialApp とディープリンク受信
│       ├── app_controller.dart  セッション/ログイン状態
│       └── theme.dart       PWA に合わせた配色とタイポグラフィ
└── test/                    単体テスト(API、認証、SSE、状態、簡易ウィジェット)
```
