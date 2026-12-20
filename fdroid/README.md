# F-Droid 配布

Android APK は GitHub Pages 上の自前 F-Droid リポジトリで配布します。
`.github/workflows/fdroid.yml` が tag `v*` の push でリリース APK をビルドし、
F-Droid リポジトリを生成して Pages へデプロイします。

- リポジトリ URL: `https://nananek.github.io/noticord/fdroid/repo`
- ランディングページ: `https://nananek.github.io/noticord/fdroid/`
- application_id: `work.chromoly.noticord`
- メタデータ: [`metadata/work.chromoly.noticord.yml`](metadata/work.chromoly.noticord.yml)

## 初回セットアップ

### 1. GitHub Pages を有効にする

リポジトリの **Settings → Pages** で Source を **GitHub Actions** にします。

### 2. 署名鍵を作る

アプリ署名鍵と、F-Droid リポジトリの index 署名鍵は別にします。どちらもリポジトリにコミットしません。

```bash
# アプリ署名鍵
keytool -genkeypair -v \
  -keystore client/android/release.jks \
  -alias noticord \
  -keyalg RSA -keysize 4096 -validity 10000

# F-Droid リポジトリ index 鍵
keytool -genkeypair -v \
  -keystore fdroid/keystore.jks \
  -alias fdroid \
  -keyalg RSA -keysize 4096 -validity 10000
```

鍵は安全な場所にバックアップしてください。失うと、インストール済みアプリの更新ができなくなります。

### 3. GitHub Actions secrets を登録する

```bash
base64 -w0 client/android/release.jks | gh secret set ANDROID_KEYSTORE_BASE64
gh secret set ANDROID_KEYSTORE_PASSWORD
gh secret set ANDROID_KEY_ALIAS
gh secret set ANDROID_KEY_PASSWORD

base64 -w0 fdroid/keystore.jks | gh secret set FDROID_KEYSTORE_BASE64
gh secret set FDROID_KEYSTORE_PASSWORD
gh secret set FDROID_KEY_ALIAS
gh secret set FDROID_KEY_PASSWORD
```

macOS では `base64 -w0` の代わりに `base64 -i client/android/release.jks` を使います。

| secret | 内容 |
|---|---|
| `ANDROID_KEYSTORE_BASE64` | アプリ署名 keystore の base64 |
| `ANDROID_KEYSTORE_PASSWORD` | keystore のパスワード |
| `ANDROID_KEY_ALIAS` | アプリ署名 key alias |
| `ANDROID_KEY_PASSWORD` | key のパスワード |
| `FDROID_KEYSTORE_BASE64` | F-Droid index 署名 keystore の base64 |
| `FDROID_KEYSTORE_PASSWORD` | index keystore のパスワード |
| `FDROID_KEY_ALIAS` | index key alias |
| `FDROID_KEY_PASSWORD` | index key のパスワード |

### 4. リリースする

```bash
git tag v0.1.0
git push origin v0.1.0
```

`.github/workflows/fdroid.yml` が次を行います。

1. secrets から `client/android/key.properties` と `client/android/release.jks` を生成
2. `flutter build apk --release --build-name="$VERSION_NAME" --build-number="$VERSION_CODE"` で release APK をビルド
3. APK を `fdroid/repo/work.chromoly.noticord_${VERSION_CODE}.apk` に配置
4. `fdroid update` で `index-v1.jar` / `index-v2.json` / アイコンを生成
5. `public/` に Pages 用のリポジトリとランディングページを組み立てる
   (`fdroid/landing.html` の `__REPO_URL__` と `__FINGERPRINT__` を置換)
6. GitHub Pages にデプロイ

バージョンは elaws-viewer 方式に合わせ、`VERSION_NAME` はタグから先頭の `v` を
除いた値、`VERSION_CODE` は `GITHUB_RUN_NUMBER` です。Flutter の
`--build-name` / `--build-number` に渡します。

## F-Droid への登録

F-Droid アプリの **設定 → リポジトリ → リポジトリを追加** で次の URL を入力します。

```
https://nananek.github.io/noticord/fdroid/repo
```

初回は index 署名の SHA-256 フィンガープリントを確認します。値はデプロイ後の
`https://nananek.github.io/noticord/fdroid/` に表示されます。手元では次で確認できます。

```bash
keytool -list -v -keystore fdroid/keystore.jks -alias fdroid | grep SHA256
```

## ローカルでリポジトリを生成する

```bash
# 1. release APK を作る(要 client/android/key.properties と keystore)
cd client
flutter build apk --release --build-name=0.1.0 --build-number=1

# 2. F-Droid リポジトリを作る
cd ..
mkdir -p fdroid/repo
cp client/build/app/outputs/flutter-apk/app-release.apk \
  fdroid/repo/work.chromoly.noticord_1.apk
cd fdroid

cat >> config.yml <<EOF
keystore: keystore.jks
repo_keyalias: fdroid
keystorepass: <password>
keypass: <password>
EOF
fdroid update --verbose
```

生成物は `fdroid/repo/` にできます。`index-v1.jar` は F-Droid クライアントが使う署名済み index です。

## 注意

- このリポジトリは **自前配布** です。f-droid.org への収録申請は別作業です。
- `fdroid/keystore.jks`、`client/android/release.jks`、`client/android/key.properties` はコミットしません。
- `fdroid/metadata/work.chromoly.noticord.yml` の `License` は仮に `Proprietary` としています。
  リポジトリのライセンス方針に合わせて更新してください。
- F-Droid クライアントは同じ署名の APK だけを更新として受理します。アプリ署名鍵を変えると、利用者は一度アンインストールする必要があります。
