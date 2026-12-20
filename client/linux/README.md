# Linux デスクトップ向けメモ

## ディープリンク (`noticord://auth`) の登録

Linux では `.desktop` ファイルと `xdg-mime` でカスタムスキームを関連付けます。
リポジトリには [`work.chromoly.noticord.desktop`](work.chromoly.noticord.desktop) を同梱しています。

```bash
# ビルド後のバイナリを PATH に置くか、Exec= を絶対パスに書き換える
install -Dm644 linux/work.chromoly.noticord.desktop ~/.local/share/applications/work.chromoly.noticord.desktop
xdg-mime default work.chromoly.noticord.desktop x-scheme-handler/noticord
```

`flutter run -d linux` で起動した場合は `noticord_client` が PATH に無いことがあるため、
`Exec=` を `build/linux/x64/release/bundle/noticord_client %u` などの絶対パスに直してください。

`linux/runner/my_application.cc` は single instance
(`G_APPLICATION_HANDLES_COMMAND_LINE | G_APPLICATION_HANDLES_OPEN`) で起動し、
起動中のウィンドウへディープリンクを引き渡します(app_links の Linux 向け手順)。
