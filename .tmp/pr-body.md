## 概要

アプリアイコンの差し替え、Noto Sans JP フォントの同梱、サイドバーのログアウトボタンの小型化。

- Android のランチャーアイコン (round 含む) を新しいデザインに差し替え
- Web 用アイコンを追加・更新: `icon.svg`、`favicon.ico`、`icon-192.png`、`icon-512.png`、`apple-touch-icon.png`
- `web/static/index.html` と `web/static/manifest.json` のアイコン参照を更新
- `client/assets/fonts/NotoSansJP.ttf` を同梱し、`pubspec.yaml` に fonts 宣言、`theme.dart` に `fontFamily: 'Noto Sans JP'` を追加
- `channel_sidebar.dart` のログアウトを小さな IconButton に変更し、`widget_test.dart` を追従

## 検証

- `flutter analyze --no-pub`: No issues found
- `flutter test --no-pub`: 全53件成功

## 補足

- この PR は仮の本文です。レビュー前に差し替えてください。
