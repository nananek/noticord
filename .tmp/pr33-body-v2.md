## 概要

アプリアイコンを新しいデザインへ差し替え、サイドバーのログアウトをアイコンのみのボタンへ変更しました。あわせて、丸型ランチャーアイコンの参照追加、フォント同梱の取りやめ、日本語ロケールの設定を行いました。

## 変更内容

### アイコン

- Android のランチャーアイコンを差し替え、丸型の `ic_launcher_round.png` を各解像度（mdpi から xxxhdpi）へ追加しました
- `client/android/app/src/main/AndroidManifest.xml` に `android:roundIcon="@mipmap/ic_launcher_round"` を追加し、丸型アイコンが実際に使われるようにしました
- Web 用に `favicon.ico`、`icon-192.png`、`icon-512.png`、`apple-touch-icon.png` を追加し、`icon.svg` を新しいデザインへ更新しました
- `web/static/index.html` で favicon と apple-touch-icon の参照を更新し、`web/static/manifest.json` に PNG アイコン 2 件を追加しました

### ログアウトボタン

- `client/lib/src/ui/channel_sidebar.dart` のログアウトを、文字ラベル付きの `OutlinedButton` から、tooltip 付きの小型 `IconButton` へ変更しました
- `client/test/widget_test.dart` の期待を、文字の検索から tooltip とアイコンの検索へ更新しました

### フォントとロケール

- `client/assets/fonts/NotoSansJP.ttf`（約 9.6 MB）の同梱を取りやめ、`client/pubspec.yaml` の fonts 宣言と `theme.dart` の `fontFamily` 固定指定、フォールバック列の `Noto Sans JP` を取り除きました
- `client/lib/src/app.dart` の `MaterialApp` に `locale: Locale('ja')`、`supportedLocales`、`localizationsDelegates` を追加し、`client/pubspec.yaml` に `flutter_localizations` の依存を足しました

## 背景

中国語グリフで表示される問題は、フォントを同梱していないことが原因ではありませんでした。同じ Flutter でフォントを同梱していない stow-stack-send では問題が出ておらず、両者の差分はロケール設定の有無でした。noticord には `MaterialApp` のロケール設定がなく、漢字のフォールバックが端末側の既定の順序で解決されていたため、中国語側の字体が選ばれることがありました。ロケールを日本語に設定するのが根本の修正であり、同梱は取りやめました。Linux では、必要なら利用者側のフォント設定で対応できます。

丸型アイコンは、ファイルを追加しただけでは使われません。`AndroidManifest.xml` への `android:roundIcon` の追加が要りました。

## 確認したこと

- [x] `flutter analyze --no-pub` で No issues found を確認しました
- [x] `flutter test --no-pub` で全 53 件の成功を確認しました
- [x] `android:roundIcon` の参照先 `ic_launcher_round.png` が 5 解像度すべてに実在することを確認しました
- [x] リポジトリ内に `Noto Sans JP` と `NotoSansJP.ttf` への参照が残っていないことを検索で確認しました
- [ ] CI が新しい head で成功すること
- [ ] 実機と実ブラウザで新しいアイコンの表示を確認すること
- [ ] 実機で日本語グリフの表示を確認すること

## チェック項目

- [x] 実装が完了し、差分が依頼の範囲だけになっている
- [x] テストを実行し、すべて通った
- [x] 攻撃者の視点で差分を検証し、見つけた問題への対応を終えた
  - 見つけた問題: 丸型アイコンが未参照でした。`AndroidManifest.xml` に `android:roundIcon` を追加して対応しました
  - 見つけた問題: 同梱フォントのライセンス表記の欠落は、同梱自体を取りやめたため消滅しました
  - 見つけた問題: 上記のほか、秘密情報の混入、外部へ送信する処理の追加、権限の変更はありませんでした。確認した観点は、アイコン参照と実ファイルの対応、フォント参照の残存、ロケール設定、ログアウトボタンの tooltip とタップ領域、テストの追従です
- [x] PR本文を一時ファイルに書いて推敲し、自動検査を通した
- [x] 差分とPR本文に、ローカルの絶対パスや、外部から開けない内部リンクが含まれていない
- [x] 差分とPR本文に、秘密情報・個人情報・環境固有の情報が含まれていない
- [ ] CI がすべて成功した

## 注意点

- フォントの同梱を取りやめたため、アプリの配布サイズは約 9.6 MB 減ります。文字の表示は端末のフォントで決まります
- ロケールは日本語に固定しました。画面の文言が日本語のみのため、stow-stack-send と同じ設定にしています
- ログアウトはアイコンのみの表示になります。tooltip は残るため、支援技術では「ログアウト」と読み上げられます
- `manifest.json` と `index.html` の `theme-color` は従来の `#2F5D50` のままです
