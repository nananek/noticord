# webe2e — Web UI 描画スモークテスト

ヘッドレス Chrome（chromedp）で noticord の Web UI を実際に開き、
描画されることを確かめるスモークテストです。

ログイン画面もアプリ画面も初期状態では `hidden` で、JavaScript の
`init()` が `/api/me` の結果を見てどちらかを表示します。JavaScript が
途中で死ぬと「背景色だけ出て中身が描画されない」状態になるため、
このテストでは次を検証します。

- ログイン画面（`#loginScreen` と `#loginUsername`）が表示されること
- 未捕捉の JavaScript 例外が発生していないこと

## 実行

```sh
bash webe2e/run.sh
```

一時 DB で admin を起動し、テスト後に後片付けまで行います。
CI では `ci.yml` の Web E2E ジョブが同じスクリプトを実行します。
Chrome（google-chrome または chromium）が PATH に必要です。
