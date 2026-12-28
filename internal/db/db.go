// Package db はシングルユーザー専用 noticord の SQLite アクセス層。
// DB を所有するのは admin プロセスのみ。WAL + busy_timeout で
// 同時アクセスに耐える。modernc.org/sqlite を使うため cgo 不要。
package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	_ "modernc.org/sqlite"

	"noticord/internal/snowflake"
)

const schema = `
CREATE TABLE IF NOT EXISTS config (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS channel_groups (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  position   INTEGER NOT NULL DEFAULT 0,
  collapsed  INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS channels (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  topic      TEXT NOT NULL DEFAULT '',
  position   INTEGER NOT NULL DEFAULT 0,
  group_id   TEXT,
  notify     INTEGER NOT NULL DEFAULT 1,
  sound      INTEGER NOT NULL DEFAULT 1,
  badge      INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS tokens (
  id           TEXT PRIMARY KEY,
  token        TEXT NOT NULL,
  name         TEXT NOT NULL DEFAULT '',
  channel_id   TEXT,
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER
);

CREATE TABLE IF NOT EXISTS subscriptions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  endpoint   TEXT NOT NULL UNIQUE,
  p256dh     TEXT NOT NULL,
  auth       TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS messages (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  snowflake  TEXT NOT NULL DEFAULT '',
  token_id   TEXT,
  channel_id TEXT,
  username   TEXT NOT NULL DEFAULT '',
  avatar     TEXT NOT NULL DEFAULT '',
  content    TEXT NOT NULL DEFAULT '',
  embeds     TEXT NOT NULL DEFAULT '[]',
  components TEXT NOT NULL DEFAULT '[]',
  author_id  TEXT NOT NULL DEFAULT '',
  raw        TEXT NOT NULL DEFAULT '',
  edited_at  INTEGER NOT NULL DEFAULT 0,
  read_at    INTEGER NOT NULL DEFAULT 0,
  awaiting   INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_messages_created ON messages(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_created_id ON messages(created_at DESC, id DESC);

-- 添付はファイルシステムではなく DB に保持する。メッセージを削除した時に
-- バイト列も必ず消えるよう FK cascade を使う。
CREATE TABLE IF NOT EXISTS attachments (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  public_id    TEXT NOT NULL UNIQUE,
  message_id   INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  filename     TEXT NOT NULL,
  description  TEXT NOT NULL DEFAULT '',
  content_type TEXT NOT NULL,
  size         INTEGER NOT NULL,
  data         BLOB NOT NULL,
  created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attachments_message ON attachments(message_id);

-- 管理画面のセッション。Cookie の生トークンは保存せず SHA-256 ハッシュだけを持つ。
CREATE TABLE IF NOT EXISTS sessions (
  token_hash   TEXT PRIMARY KEY,
  auth_method  TEXT NOT NULL,
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

-- WebAuthn パスキー。公開鍵は将来の大きな鍵も入るよう BLOB で保持する。
CREATE TABLE IF NOT EXISTS passkeys (
  id              TEXT PRIMARY KEY,
  credential_id   BLOB NOT NULL UNIQUE,
  public_key      BLOB NOT NULL,
  transports      TEXT NOT NULL DEFAULT '[]',
  sign_count      INTEGER NOT NULL DEFAULT 0,
  flags           INTEGER NOT NULL DEFAULT 0,
  backup_eligible INTEGER NOT NULL DEFAULT 0,
  backup_state    INTEGER NOT NULL DEFAULT 0,
  aaguid          BLOB,
  name            TEXT NOT NULL DEFAULT '',
  created_at      INTEGER NOT NULL,
  last_used_at    INTEGER NOT NULL DEFAULT 0
);

-- WebAuthn の登録/ログイン ceremony 状態。5分で失効し、1回だけ消費する。
CREATE TABLE IF NOT EXISTS webauthn_ceremonies (
  token_hash   TEXT PRIMARY KEY,
  kind         TEXT NOT NULL,
  session_hash TEXT NOT NULL DEFAULT '',
  data         TEXT NOT NULL,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_webauthn_ceremonies_expires ON webauthn_ceremonies(expires_at);

-- アプリ認証(ブラウザリダイレクト)の1回限りのコード。5分で失効し、1回だけ交換できる。
-- 平文のコードは保存せず SHA-256 ハッシュだけを持つ。
CREATE TABLE IF NOT EXISTS app_auth_codes (
  code_hash  TEXT PRIMARY KEY,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_app_auth_codes_expires ON app_auth_codes(expires_at);

-- アプリ(端末)に発行したデバイストークン。平文は発行時の応答にだけ含め、
-- DB には SHA-256 ハッシュだけを保存する。
CREATE TABLE IF NOT EXISTS device_tokens (
  id           TEXT PRIMARY KEY,
  token_hash   TEXT NOT NULL UNIQUE,
  device_name  TEXT NOT NULL DEFAULT '',
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL DEFAULT 0
);

-- Discord 互換 Bot。ID は snowflake で、application ID / bot user ID と同じ値を使う。
-- トークンの平文は保存せず SHA-256 ハッシュだけを持つ。
CREATE TABLE IF NOT EXISTS fcm_tokens (
    device_token_id TEXT PRIMARY KEY REFERENCES device_tokens(id),
    fcm_token TEXT NOT NULL UNIQUE,
    updated_at INTEGER NOT NULL DEFAULT 0,
    data_only INTEGER NOT NULL DEFAULT 0
);
-- 端末ごとに表示中の FCM 通知。既読時に取り消す宛先を引くために使う。
CREATE TABLE IF NOT EXISTS active_notifications (
    device_token_id TEXT NOT NULL,
    channel_id      TEXT NOT NULL,
    updated_at      INTEGER NOT NULL,
    PRIMARY KEY (device_token_id, channel_id)
);
CREATE INDEX IF NOT EXISTS idx_active_notifications_channel ON active_notifications(channel_id);
-- チャンネルごとの既読世代。送信中に既読になった通知を完了時に取り消すために使う。
CREATE TABLE IF NOT EXISTS channel_reads (
    channel_id TEXT PRIMARY KEY,
    generation INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS bots (
  id              TEXT PRIMARY KEY,
  name            TEXT NOT NULL,
  token_hash      TEXT NOT NULL DEFAULT '',
  token_issued_at INTEGER NOT NULL DEFAULT 0,
  is_default      INTEGER NOT NULL DEFAULT 0,
  created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_bots_token ON bots(token_hash);

-- Bot の interaction。応答に使う token は平文を保存せず SHA-256 ハッシュだけを持つ。
CREATE TABLE IF NOT EXISTS bot_interactions (
  id                  TEXT PRIMARY KEY,
  token_hash          TEXT NOT NULL,
  application_id      TEXT NOT NULL,
  guild_id            TEXT NOT NULL DEFAULT '',
  channel_id          TEXT NOT NULL,
  message_id          INTEGER NOT NULL,
  user_id             TEXT NOT NULL DEFAULT '',
  custom_id           TEXT NOT NULL DEFAULT '',
  component_type      INTEGER NOT NULL DEFAULT 2,
  "values"            TEXT NOT NULL DEFAULT '[]',
  status              TEXT NOT NULL DEFAULT 'pending',
  response_type       INTEGER NOT NULL DEFAULT 0,
  response_data       TEXT NOT NULL DEFAULT '',
  original_message_id INTEGER NOT NULL DEFAULT 0,
  created_at          INTEGER NOT NULL,
  expires_at          INTEGER NOT NULL,
  origin_client       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_bot_interactions_expires ON bot_interactions(expires_at);
CREATE INDEX IF NOT EXISTS idx_bot_interactions_token ON bot_interactions(token_hash);
`

// Open は SQLite を開き、スキーマ適用と旧DBのマイグレーションを行う。
func Open(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", path)
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite はプロセス内では単一書き込みが安全。単一ユーザー用途なので接続数を絞り
	// "database is locked" を避ける(プロセス間は busy_timeout が吸収する)。
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, err
	}
	if err := migrate(d); err != nil {
		d.Close()
		return nil, err
	}
	if _, err := EnsureBotIdentity(d); err != nil {
		d.Close()
		return nil, err
	}
	if _, err := EnsureDefaultBot(d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// hasColumn は table に col 列が存在するかを PRAGMA table_info で判定する。
func hasColumn(d *sql.DB, table, col string) (bool, error) {
	rows, err := d.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid       int
			name      string
			ctype     string
			notnull   int
			dfltValue any
			pk        int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == col {
			return true, nil
		}
	}
	return false, rows.Err()
}

// migrate は旧スキーマ(channels 無し・channel_id 無し)の既存DBを安全に更新する。
// SQLite は列の IF NOT EXISTS 不可なので存在判定してから ADD COLUMN する。
// 既存トークン/履歴は失わず、既定チャンネル #general へ移行する。
func migrate(d *sql.DB) error {
	// 旧DB向けの欠落列追加(新規DBでは schema が既に持つので no-op)。
	readAtAdded := false
	awaitingAdded := false
	for _, m := range []struct{ table, col, ddl string }{
		{"tokens", "channel_id", "ALTER TABLE tokens ADD COLUMN channel_id TEXT"},
		{"messages", "channel_id", "ALTER TABLE messages ADD COLUMN channel_id TEXT"},
		{"messages", "avatar", "ALTER TABLE messages ADD COLUMN avatar TEXT NOT NULL DEFAULT ''"},
		{"messages", "snowflake", "ALTER TABLE messages ADD COLUMN snowflake TEXT NOT NULL DEFAULT ''"},
		{"messages", "components", "ALTER TABLE messages ADD COLUMN components TEXT NOT NULL DEFAULT '[]'"},
		{"messages", "author_id", "ALTER TABLE messages ADD COLUMN author_id TEXT NOT NULL DEFAULT ''"},
		{"messages", "edited_at", "ALTER TABLE messages ADD COLUMN edited_at INTEGER NOT NULL DEFAULT 0"},
		// メッセージ単位の既読時刻(0=未読)と Bot 投稿の未対応フラグ。
		{"messages", "read_at", "ALTER TABLE messages ADD COLUMN read_at INTEGER NOT NULL DEFAULT 0"},
		{"messages", "awaiting", "ALTER TABLE messages ADD COLUMN awaiting INTEGER NOT NULL DEFAULT 0"},
		// チャンネルのグルーピングと通知設定(既定はグループ無し・全ON)。
		{"channels", "group_id", "ALTER TABLE channels ADD COLUMN group_id TEXT"},
		{"channels", "notify", "ALTER TABLE channels ADD COLUMN notify INTEGER NOT NULL DEFAULT 1"},
		{"channels", "sound", "ALTER TABLE channels ADD COLUMN sound INTEGER NOT NULL DEFAULT 1"},
		{"channels", "badge", "ALTER TABLE channels ADD COLUMN badge INTEGER NOT NULL DEFAULT 1"},
		// モーダルの配信先（操作したクライアント）の記録。
		{"bot_interactions", "origin_client", "ALTER TABLE bot_interactions ADD COLUMN origin_client TEXT NOT NULL DEFAULT ''"},
		// コンポーネントの種別(ボタン=2 / 文字列セレクト=3)と選択値。
		{"bot_interactions", "component_type", "ALTER TABLE bot_interactions ADD COLUMN component_type INTEGER NOT NULL DEFAULT 2"},
		{"bot_interactions", "values", "ALTER TABLE bot_interactions ADD COLUMN \"values\" TEXT NOT NULL DEFAULT '[]'"},
		// data-only FCM 通知に対応した端末か(既存端末は従来表示のまま)。
		{"fcm_tokens", "data_only", "ALTER TABLE fcm_tokens ADD COLUMN data_only INTEGER NOT NULL DEFAULT 0"},
	} {
		ok, err := hasColumn(d, m.table, m.col)
		if err != nil {
			return err
		}
		if !ok {
			if _, err := d.Exec(m.ddl); err != nil {
				return err
			}
			if m.table == "messages" && m.col == "read_at" {
				readAtAdded = true
			}
			if m.table == "messages" && m.col == "awaiting" {
				awaitingAdded = true
			}
		}
	}
	// 旧DBの token_id NULL は未読判定・一括削除の述語と揃えるため '' に正規化する。
	if _, err := d.Exec("UPDATE messages SET token_id='' WHERE token_id IS NULL"); err != nil {
		return err
	}
	if err := migrateMessageReadAt(d, readAtAdded, awaitingAdded); err != nil {
		return err
	}
	if err := migrateAttachmentPublicIDs(d); err != nil {
		return err
	}
	if err := migrateMessageSnowflakes(d); err != nil {
		return err
	}

	// channel_id 列が確実に存在してから(旧DBでは上の ALTER 後)インデックスを張る。
	for _, idx := range []string{
		"CREATE INDEX IF NOT EXISTS idx_messages_channel ON messages(channel_id, created_at DESC)",
		"CREATE INDEX IF NOT EXISTS idx_messages_channel_created ON messages(channel_id, created_at DESC, id DESC)",
		"CREATE INDEX IF NOT EXISTS idx_messages_channel_read ON messages(channel_id, read_at)",
		"CREATE INDEX IF NOT EXISTS idx_messages_channel_awaiting ON messages(channel_id, awaiting)",
		"CREATE INDEX IF NOT EXISTS idx_messages_created_id ON messages(created_at DESC, id DESC)",
		"CREATE INDEX IF NOT EXISTS idx_tokens_channel ON tokens(channel_id)",
	} {
		if _, err := d.Exec(idx); err != nil {
			return err
		}
	}

	// 既定チャンネルを保証し、未割り当てのトークン/メッセージを移行する。
	def, err := EnsureDefaultChannel(d)
	if err != nil {
		return err
	}
	if _, err := d.Exec("UPDATE tokens SET channel_id=? WHERE channel_id IS NULL OR channel_id=''", def); err != nil {
		return err
	}
	if _, err := d.Exec("UPDATE messages SET channel_id=? WHERE channel_id IS NULL OR channel_id=''", def); err != nil {
		return err
	}
	return nil
}

// messagesReadAtMigrationKey は既読時刻 backfill の完了を記録する config のキー。
// 列の有無ではなくこのマーカーで管理し、途中終了後の再起動でも一度だけ実行する。
const messagesReadAtMigrationKey = "messages_read_at_migrated"

func columnIndex(d interface {
	Query(string, ...any) (*sql.Rows, error)
}, table, col string) (int, error) {
	rows, err := d.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return -1, err
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var (
			cid       int
			name      string
			ctype     string
			notnull   int
			dfltValue any
			pk        int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return -1, err
		}
		if name == col {
			return i, nil
		}
		i++
	}
	if err := rows.Err(); err != nil {
		return -1, err
	}
	return -1, nil
}

// migrateMessageReadAt は未読管理導入前の既存メッセージを既読(read_at=created_at)へ
// 移行する。config の永続マーカーで完了を管理し、backfill とマーカー書き込みを
// 同じトランザクションで行うため、途中終了しても次回の Open で安全に再実行できる。
//
// read_at 列が既に存在する「部分移行」DBでは、旧行も新着の未読通知も read_at=0 に
// 見えるため、列の追加状況・channel_reads の既読時刻・旧 backfill の痕跡から
// 旧行を特定する。特定できない行は新着未読を誤って既読にしない側に倒す。
func migrateMessageReadAt(d *sql.DB, readAtAdded, awaitingAdded bool) error {
	done, err := GetConfig(d, messagesReadAtMigrationKey)
	if err != nil {
		return err
	}
	if done != "" {
		return nil
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	rollback := func(err error) error {
		_ = tx.Rollback()
		return err
	}

	backfillAll := func() error {
		_, err := tx.Exec("UPDATE messages SET read_at=created_at WHERE read_at=0")
		return err
	}

	switch {
	case readAtAdded || awaitingAdded:
		// read_at を今回追加した、または awaiting が無かった(旧 #78 の ALTER 途中で
		// 止まった状態)。後者では awaiting 列を要求する新コードの INSERT が走って
		// いないため、既存行はすべて未読管理導入前の行とみなせる。
		if err := backfillAll(); err != nil {
			return rollback(err)
		}
	default:
		// 両列が既に存在する。旧 #78 の backfill が成功した DB には
		// read_at=created_at (>0) の旧行が残っているので、再 backfill しない。
		var priorBackfill int
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM messages WHERE read_at > 0 AND read_at = created_at",
		).Scan(&priorBackfill); err != nil {
			return rollback(err)
		}
		if priorBackfill > 0 {
			break
		}

		// 未読管理導入後の schema で作られた DB は edited_at, read_at, awaiting,
		// created_at がこの順で連結している。ALTER で列を足した旧 DB とは並びが
		// 異なるため、read_at=0 の行はすべて新しい未読として扱う。
		editedPos, err := columnIndex(tx, "messages", "edited_at")
		if err != nil {
			return rollback(err)
		}
		readPos, err := columnIndex(tx, "messages", "read_at")
		if err != nil {
			return rollback(err)
		}
		awaitingPos, err := columnIndex(tx, "messages", "awaiting")
		if err != nil {
			return rollback(err)
		}
		createdPos, err := columnIndex(tx, "messages", "created_at")
		if err != nil {
			return rollback(err)
		}
		if editedPos >= 0 && editedPos+1 == readPos && readPos+1 == awaitingPos && awaitingPos+1 == createdPos {
			// 実際にアプリが作った新スキーマ DB には bot 識別子が初期化されている。
			// 素のテスト用 DB など初期化前なら部分移行として下の回復処理へ進む。
			var botKeys int
			if err := tx.QueryRow(
				"SELECT COUNT(*) FROM config WHERE key IN ('bot_application_id','bot_user_id')",
			).Scan(&botKeys); err != nil {
				return rollback(err)
			}
			if botKeys > 0 {
				break
			}
		}

		// 既読時刻の記録が無いチャンネルは境界が引けない。DB 全体に新しいメール
		// ボックス機能の痕跡(read_at>0 / awaiting=1)が一切無ければ、未読管理導入前
		// から一度も新機能が動いていない部分移行 DB と判断して残りを既読にする。
		// 痕跡がある場合は新着未読を守るため、境界の無い行は read_at=0 のまま残す。
		var evidence int
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM messages WHERE read_at > 0 OR awaiting = 1",
		).Scan(&evidence); err != nil {
			return rollback(err)
		}

		// ALTER で列が末尾に追加された旧スキーマの部分移行状態。
		// channel_reads.updated_at 以前のメッセージは最後にチャンネルを開いた時点で
		// 既に見えていた旧行なので既読にする。それより新しい行は新着未読の可能性が
		// あるため触らない。
		if _, err := tx.Exec(`
			UPDATE messages SET read_at=created_at
			WHERE read_at=0
			  AND EXISTS (
			    SELECT 1 FROM channel_reads cr
			    WHERE cr.channel_id = messages.channel_id
			      AND cr.updated_at > 0
			      AND messages.created_at <= cr.updated_at
			  )`); err != nil {
			return rollback(err)
		}

		if evidence == 0 {
			if _, err := tx.Exec(`
				UPDATE messages SET read_at=created_at
				WHERE read_at=0
				  AND NOT EXISTS (
				    SELECT 1 FROM channel_reads cr
				    WHERE cr.channel_id = messages.channel_id
				      AND cr.updated_at > 0
				  )`); err != nil {
				return rollback(err)
			}
		}
	}

	if _, err := tx.Exec(
		"INSERT INTO config(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
		messagesReadAtMigrationKey, "1",
	); err != nil {
		return rollback(err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// migrateMessageSnowflakes assigns Discord-shaped IDs to messages stored before
// the snowflake column existed. Every message gets a distinct ID exactly once.
func migrateMessageSnowflakes(d *sql.DB) error {
	rows, err := d.Query("SELECT id FROM messages WHERE snowflake IS NULL OR snowflake='' ORDER BY id")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := d.Exec("UPDATE messages SET snowflake=? WHERE id=?", snowflake.Next(), id); err != nil {
			return err
		}
	}
	_, err = d.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_snowflake ON messages(snowflake) WHERE snowflake <> ''")
	return err
}

// migrateAttachmentPublicIDs gives attachments created before public IDs were
// introduced a stable, Discord-shaped ID. These IDs deliberately live outside
// the files[n] index range, so retaining an attachment can never be confused
// with metadata for a new upload.
func migrateAttachmentPublicIDs(d *sql.DB) error {
	ok, err := hasColumn(d, "attachments", "public_id")
	if err != nil {
		return err
	}
	if !ok {
		if _, err := d.Exec("ALTER TABLE attachments ADD COLUMN public_id TEXT"); err != nil {
			return err
		}
	}

	rows, err := d.Query("SELECT id FROM attachments WHERE public_id IS NULL OR public_id='' ORDER BY id")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := d.Exec("UPDATE attachments SET public_id=? WHERE id=?", newID(), id); err != nil {
			return err
		}
	}
	_, err = d.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_attachments_public_id ON attachments(public_id)")
	return err
}

// ---- 乱数ユーティリティ ----

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// newID は Discord の snowflake に見た目を寄せた 18 桁の数値文字列を返す。
func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	n := binary.BigEndian.Uint64(b)
	id := n%900000000000000000 + 100000000000000000
	return strconv.FormatUint(id, 10)
}

// ---- config ----

func GetConfig(d *sql.DB, key string) (string, error) {
	var v string
	err := d.QueryRow("SELECT value FROM config WHERE key=?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func SetConfig(d *sql.DB, key, value string) error {
	_, err := d.Exec(
		"INSERT INTO config(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
		key, value)
	return err
}

// EnsureSecret は config[key] に 32 バイトの乱数が無ければ生成して永続化し、その値を返す。
// INSERT OR IGNORE で原子的に確定するため、複数プロセスが同時に呼んでも同じ値になる。
func EnsureSecret(d *sql.DB, key string) ([]byte, error) {
	if _, err := d.Exec("INSERT OR IGNORE INTO config(key,value) VALUES(?,?)", key, randHex(32)); err != nil {
		return nil, err
	}
	v, err := GetConfig(d, key)
	if err != nil {
		return nil, err
	}
	b, err := hex.DecodeString(v)
	if err != nil || len(b) != 32 {
		return nil, fmt.Errorf("config %q does not hold a 32-byte hex secret", key)
	}
	return b, nil
}

// VAPID は Web Push の鍵ペアと subject。
type VAPID struct {
	Public  string
	Private string
	Subject string
}

// EnsureVAPID は鍵が無ければ生成して永続化する。INSERT OR IGNORE で原子的に確定する。
func EnsureVAPID(d *sql.DB, subject string) (VAPID, error) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return VAPID{}, err
	}
	tx, err := d.Begin()
	if err != nil {
		return VAPID{}, err
	}
	// 既に存在すれば無視される(=最初の書き込みが勝つ)。
	if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('vapid_private',?)", priv); err != nil {
		tx.Rollback()
		return VAPID{}, err
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('vapid_public',?)", pub); err != nil {
		tx.Rollback()
		return VAPID{}, err
	}
	if subject != "" {
		if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('vapid_subject',?)", subject); err != nil {
			tx.Rollback()
			return VAPID{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return VAPID{}, err
	}
	return LoadVAPID(d)
}

// LoadVAPID は保存済みの鍵を読み出す(未生成なら空文字)。
func LoadVAPID(d *sql.DB) (VAPID, error) {
	var v VAPID
	var err error
	if v.Public, err = GetConfig(d, "vapid_public"); err != nil {
		return v, err
	}
	if v.Private, err = GetConfig(d, "vapid_private"); err != nil {
		return v, err
	}
	if v.Subject, err = GetConfig(d, "vapid_subject"); err != nil {
		return v, err
	}
	if v.Subject == "" {
		v.Subject = "mailto:admin@example.com"
	}
	return v, nil
}

// ---- channels ----

type Channel struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Topic         string `json:"topic"`
	Position      int    `json:"position"`
	GroupID       string `json:"group_id"` // "" = 未所属
	Notify        bool   `json:"notify"`   // Web Push を送るか
	Sound         bool   `json:"sound"`    // 画面表示中のチャイムを鳴らすか
	Badge         bool   `json:"badge"`    // 未読バッジを表示するか
	CreatedAt     int64  `json:"created_at"`
	WebhookCount  int    `json:"webhook_count"`
	LastMessageAt int64  `json:"last_message_at"`
	UnreadCount   int    `json:"unread_count"`
	AwaitingCount int    `json:"awaiting_count"`
}

// EnsureDefaultChannel はチャンネルが1つも無ければ #general を作り、その ID を返す。
// 既にあれば最も古い(position, created_at)チャンネルの ID を返す。
func EnsureDefaultChannel(d *sql.DB) (string, error) {
	var id string
	err := d.QueryRow("SELECT id FROM channels ORDER BY position, created_at LIMIT 1").Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	c, err := CreateChannel(d, "general", "")
	if err != nil {
		return "", err
	}
	// Webhook 専用コンセプト: 既定チャンネルにも Webhook を1つ用意しておく。
	if _, err := CreateToken(d, c.ID, "general"); err != nil {
		return "", err
	}
	return c.ID, nil
}

func CreateChannel(d *sql.DB, name, topic string) (Channel, error) {
	var pos int
	// 末尾に追加するため現在の最大 position+1 を採番する。
	_ = d.QueryRow("SELECT COALESCE(MAX(position),-1)+1 FROM channels").Scan(&pos)
	c := Channel{ID: newID(), Name: name, Topic: topic, Position: pos,
		Notify: true, Sound: true, Badge: true, CreatedAt: time.Now().Unix()}
	_, err := d.Exec("INSERT INTO channels(id,name,topic,position,group_id,notify,sound,badge,created_at) VALUES(?,?,?,?,NULL,1,1,1,?)",
		c.ID, c.Name, c.Topic, c.Position, c.CreatedAt)
	return c, err
}

// scanChannel は通知フラグ(INTEGER)を bool へ詰め替えつつ1行を読む。
// 集計列(webhook 数・最終メッセージ時刻)を読むかは withStats で切り替える。
func scanChannel(s interface{ Scan(...any) error }, withStats bool) (Channel, error) {
	var c Channel
	var notify, sound, badge int
	dst := []any{&c.ID, &c.Name, &c.Topic, &c.Position, &c.GroupID, &notify, &sound, &badge, &c.CreatedAt}
	if withStats {
		dst = append(dst, &c.WebhookCount, &c.LastMessageAt, &c.UnreadCount, &c.AwaitingCount)
	}
	if err := s.Scan(dst...); err != nil {
		return c, err
	}
	c.Notify, c.Sound, c.Badge = notify != 0, sound != 0, badge != 0
	return c, nil
}

const channelCols = "id,name,topic,position,COALESCE(group_id,''),notify,sound,badge,created_at"

// unreadMessagePredicate は「未読」の定義。scanMessage の m.Unread と揃える。
const unreadMessagePredicate = "COALESCE(token_id,'') <> '' AND COALESCE(read_at,0) = 0"

// ListChannels は各チャンネルの webhook 数・最終メッセージ時刻・未読/未対応件数を集計して返す。
func ListChannels(d *sql.DB) ([]Channel, error) {
	rows, err := d.Query(`
		SELECT c.id, c.name, c.topic, c.position, COALESCE(c.group_id,''), c.notify, c.sound, c.badge, c.created_at,
		       (SELECT COUNT(*) FROM tokens t WHERE t.channel_id = c.id),
		       COALESCE((SELECT MAX(m.created_at) FROM messages m WHERE m.channel_id = c.id), 0),
		       (SELECT COUNT(*) FROM messages m WHERE m.channel_id = c.id AND COALESCE(m.token_id,'') <> '' AND COALESCE(m.read_at,0) = 0),
		       (SELECT COUNT(*) FROM messages m WHERE m.channel_id = c.id AND m.awaiting = 1)
		FROM channels c
		ORDER BY c.position, c.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		c, err := scanChannel(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func GetChannel(d *sql.DB, id string) (*Channel, error) {
	c, err := scanChannel(d.QueryRow("SELECT "+channelCols+" FROM channels WHERE id=?", id), false)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// UpdateChannel は名前・トピック・所属グループ・通知設定をまとめて上書きする。
// group_id が空文字なら未所属(NULL)にする。
func UpdateChannel(d *sql.DB, c Channel) error {
	var gid any
	if c.GroupID != "" {
		gid = c.GroupID
	}
	_, err := d.Exec(
		"UPDATE channels SET name=?, topic=?, group_id=?, notify=?, sound=?, badge=? WHERE id=?",
		c.Name, c.Topic, gid, b2i(c.Notify), b2i(c.Sound), b2i(c.Badge), c.ID)
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// LayoutItem はサイドバー上の1チャンネルの並び順と所属グループを表す。
// GroupID が空文字なら未所属(NULL)。
type LayoutItem struct {
	ID      string `json:"id"`
	GroupID string `json:"group_id"`
}

// SetChannelLayout は与えられた順に position を 0..n-1 で振り直し、
// 各チャンネルの所属グループも一括更新する(ドラッグ&ドロップの永続化)。
func SetChannelLayout(d *sql.DB, items []LayoutItem) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	for i, it := range items {
		var gid any
		if it.GroupID != "" {
			gid = it.GroupID
		}
		if _, err := tx.Exec("UPDATE channels SET position=?, group_id=? WHERE id=?", i, gid, it.ID); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// DeleteChannel はチャンネルと、それに紐付くトークン・メッセージをまとめて削除する。
func DeleteChannel(d *sql.DB, id string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		"DELETE FROM active_notifications WHERE channel_id=?",
		"DELETE FROM channel_reads WHERE channel_id=?",
		"DELETE FROM messages WHERE channel_id=?",
		"DELETE FROM tokens WHERE channel_id=?",
		"DELETE FROM channels WHERE id=?",
	} {
		if _, err := tx.Exec(q, id); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func CountChannels(d *sql.DB) (int, error) {
	var n int
	err := d.QueryRow("SELECT COUNT(*) FROM channels").Scan(&n)
	return n, err
}

// ---- channel groups(チャンネルのグルーピング) ----

type Group struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Position  int    `json:"position"`
	Collapsed bool   `json:"collapsed"`
	CreatedAt int64  `json:"created_at"`
}

func ListGroups(d *sql.DB) ([]Group, error) {
	rows, err := d.Query("SELECT id,name,position,collapsed,created_at FROM channel_groups ORDER BY position, created_at")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Group
	for rows.Next() {
		var g Group
		var collapsed int
		if err := rows.Scan(&g.ID, &g.Name, &g.Position, &collapsed, &g.CreatedAt); err != nil {
			return nil, err
		}
		g.Collapsed = collapsed != 0
		out = append(out, g)
	}
	return out, rows.Err()
}

func GetGroup(d *sql.DB, id string) (*Group, error) {
	var g Group
	var collapsed int
	err := d.QueryRow("SELECT id,name,position,collapsed,created_at FROM channel_groups WHERE id=?", id).
		Scan(&g.ID, &g.Name, &g.Position, &collapsed, &g.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	g.Collapsed = collapsed != 0
	return &g, nil
}

func CreateGroup(d *sql.DB, name string) (Group, error) {
	var pos int
	_ = d.QueryRow("SELECT COALESCE(MAX(position),-1)+1 FROM channel_groups").Scan(&pos)
	g := Group{ID: newID(), Name: name, Position: pos, CreatedAt: time.Now().Unix()}
	_, err := d.Exec("INSERT INTO channel_groups(id,name,position,collapsed,created_at) VALUES(?,?,?,0,?)",
		g.ID, g.Name, g.Position, g.CreatedAt)
	return g, err
}

func UpdateGroup(d *sql.DB, id, name string, collapsed bool) error {
	_, err := d.Exec("UPDATE channel_groups SET name=?, collapsed=? WHERE id=?", name, b2i(collapsed), id)
	return err
}

// DeleteGroup はグループを削除し、所属していたチャンネルを未所属(NULL)へ戻す。
func DeleteGroup(d *sql.DB, id string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE channels SET group_id=NULL WHERE group_id=?", id); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec("DELETE FROM channel_groups WHERE id=?", id); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func ReorderGroups(d *sql.DB, orderedIDs []string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	for i, id := range orderedIDs {
		if _, err := tx.Exec("UPDATE channel_groups SET position=? WHERE id=?", i, id); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ---- tokens ----

type Token struct {
	ID         string `json:"id"`
	Token      string `json:"token"`
	Name       string `json:"name"`
	ChannelID  string `json:"channel_id"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
}

func CreateToken(d *sql.DB, channelID, name string) (Token, error) {
	t := Token{ID: newID(), Token: randHex(32), Name: name, ChannelID: channelID, CreatedAt: time.Now().Unix()}
	_, err := d.Exec("INSERT INTO tokens(id,token,name,channel_id,created_at) VALUES(?,?,?,?,?)",
		t.ID, t.Token, t.Name, t.ChannelID, t.CreatedAt)
	return t, err
}

const tokenCols = "id,token,name,COALESCE(channel_id,''),created_at,COALESCE(last_used_at,0)"

func scanToken(s interface{ Scan(...any) error }) (Token, error) {
	var t Token
	err := s.Scan(&t.ID, &t.Token, &t.Name, &t.ChannelID, &t.CreatedAt, &t.LastUsedAt)
	return t, err
}

func ListTokensByChannel(d *sql.DB, channelID string) ([]Token, error) {
	rows, err := d.Query("SELECT "+tokenCols+" FROM tokens WHERE channel_id=? ORDER BY created_at DESC", channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Token
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func GetToken(d *sql.DB, id string) (*Token, error) {
	t, err := scanToken(d.QueryRow("SELECT "+tokenCols+" FROM tokens WHERE id=?", id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func DeleteToken(d *sql.DB, id string) error {
	_, err := d.Exec("DELETE FROM tokens WHERE id=?", id)
	return err
}

func TouchToken(d *sql.DB, id string) error {
	_, err := d.Exec("UPDATE tokens SET last_used_at=? WHERE id=?", time.Now().Unix(), id)
	return err
}

// ---- subscriptions ----

type Subscription struct {
	ID        int64  `json:"id"`
	Endpoint  string `json:"endpoint"`
	P256dh    string `json:"p256dh"`
	Auth      string `json:"auth"`
	CreatedAt int64  `json:"created_at"`
}

func AddSubscription(d *sql.DB, endpoint, p256dh, auth string) error {
	_, err := d.Exec(`INSERT INTO subscriptions(endpoint,p256dh,auth,created_at) VALUES(?,?,?,?)
		ON CONFLICT(endpoint) DO UPDATE SET p256dh=excluded.p256dh, auth=excluded.auth`,
		endpoint, p256dh, auth, time.Now().Unix())
	return err
}

func ListSubscriptions(d *sql.DB) ([]Subscription, error) {
	rows, err := d.Query("SELECT id,endpoint,p256dh,auth,created_at FROM subscriptions ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		var s Subscription
		if err := rows.Scan(&s.ID, &s.Endpoint, &s.P256dh, &s.Auth, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func DeleteSubscriptionByEndpoint(d *sql.DB, endpoint string) error {
	_, err := d.Exec("DELETE FROM subscriptions WHERE endpoint=?", endpoint)
	return err
}

// ---- messages ----

type Message struct {
	ID          int64        `json:"id"`
	Snowflake   string       `json:"-"`
	TokenID     string       `json:"token_id"`
	ChannelID   string       `json:"channel_id"`
	Username    string       `json:"username"`
	Avatar      string       `json:"avatar"`
	Content     string       `json:"content"`
	Embeds      string       `json:"embeds"`
	Components  string       `json:"components"`
	AuthorID    string       `json:"-"`
	Raw         string       `json:"raw"`
	EditedAt    int64        `json:"edited_at,omitempty"`
	ReadAt      int64        `json:"read_at"`
	Awaiting    bool         `json:"awaiting"`
	Unread      bool         `json:"unread"`
	CreatedAt   int64        `json:"created_at"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// Attachment はメッセージに紐づく画像。Data は API 応答へ JSON 化しない。
// URL は admin API が応答時に付与する一時的な表示用の相対 URL であり、DB には保存しない。
type Attachment struct {
	ID          int64  `json:"-"`
	PublicID    string `json:"id"`
	MessageID   int64  `json:"-"`
	Filename    string `json:"filename"`
	Description string `json:"description,omitempty"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Data        []byte `json:"-"`
	CreatedAt   int64  `json:"created_at"`
	URL         string `json:"url,omitempty"`
}

// HasInteractiveComponents は components JSON に中身のある action row が
// 1 つ以上含まれるかを返す。"[]" や空 row のみは false。
func HasInteractiveComponents(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return false
	}
	var rows []struct {
		Components []json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
		return false
	}
	for _, row := range rows {
		for _, c := range row.Components {
			part := strings.TrimSpace(string(c))
			if part == "" || part == "null" {
				continue
			}
			var obj map[string]json.RawMessage
			if json.Unmarshal(c, &obj) == nil && len(obj) > 0 {
				return true
			}
		}
	}
	return false
}

func normalizeMessage(m *Message) {
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().Unix()
	}
	if m.Snowflake == "" {
		m.Snowflake = snowflake.Next()
	}
	if m.Embeds == "" {
		m.Embeds = "[]"
	}
	if m.Components == "" {
		m.Components = "[]"
	}
	// Bot 投稿で interactive な components を持つものは未対応として作る。
	if m.AuthorID != "" && m.TokenID == "" {
		m.Awaiting = HasInteractiveComponents(m.Components)
	} else {
		m.Awaiting = false
	}
}

func AddMessage(d *sql.DB, m Message) (int64, error) {
	normalizeMessage(&m)
	res, err := d.Exec(
		"INSERT INTO messages(snowflake,token_id,channel_id,username,avatar,content,embeds,components,author_id,raw,edited_at,read_at,awaiting,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		m.Snowflake, m.TokenID, m.ChannelID, m.Username, m.Avatar, m.Content, m.Embeds, m.Components, m.AuthorID, m.Raw, m.EditedAt, m.ReadAt, boolInt(m.Awaiting), m.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// AddMessageWithAttachments はメッセージと添付を単一トランザクションで保存する。
// 途中で失敗しても、履歴や BLOB の残骸を残さない。
func AddMessageWithAttachments(d *sql.DB, m Message, attachments []Attachment) (int64, []Attachment, error) {
	normalizeMessage(&m)
	tx, err := d.Begin()
	if err != nil {
		return 0, nil, err
	}
	rollback := func(err error) (int64, []Attachment, error) {
		_ = tx.Rollback()
		return 0, nil, err
	}
	res, err := tx.Exec(
		"INSERT INTO messages(snowflake,token_id,channel_id,username,avatar,content,embeds,components,author_id,raw,edited_at,read_at,awaiting,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		m.Snowflake, m.TokenID, m.ChannelID, m.Username, m.Avatar, m.Content, m.Embeds, m.Components, m.AuthorID, m.Raw, m.EditedAt, m.ReadAt, boolInt(m.Awaiting), m.CreatedAt)
	if err != nil {
		return rollback(err)
	}
	mid, err := res.LastInsertId()
	if err != nil {
		return rollback(err)
	}
	created, err := insertAttachments(tx, mid, attachments)
	if err != nil {
		return rollback(err)
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return mid, created, nil
}

func insertAttachments(tx *sql.Tx, messageID int64, attachments []Attachment) ([]Attachment, error) {
	out := make([]Attachment, 0, len(attachments))
	for _, a := range attachments {
		if a.CreatedAt == 0 {
			a.CreatedAt = time.Now().Unix()
		}
		a.MessageID = messageID
		a.PublicID = newID()
		res, err := tx.Exec(
			"INSERT INTO attachments(public_id,message_id,filename,description,content_type,size,data,created_at) VALUES(?,?,?,?,?,?,?,?)",
			a.PublicID, a.MessageID, a.Filename, a.Description, a.ContentType, a.Size, a.Data, a.CreatedAt)
		if err != nil {
			return nil, err
		}
		a.ID, err = res.LastInsertId()
		if err != nil {
			return nil, err
		}
		a.Data = nil // callers use metadata; bytes stay in SQLite until explicitly requested.
		out = append(out, a)
	}
	return out, nil
}

const messageCols = "id,COALESCE(snowflake,''),COALESCE(token_id,''),COALESCE(channel_id,''),username,avatar,content,embeds,COALESCE(components,'[]'),COALESCE(author_id,''),raw,edited_at,COALESCE(read_at,0),COALESCE(awaiting,0),created_at"

func scanMessage(row interface{ Scan(...any) error }, m *Message) error {
	var awaiting int
	if err := row.Scan(&m.ID, &m.Snowflake, &m.TokenID, &m.ChannelID, &m.Username, &m.Avatar, &m.Content, &m.Embeds, &m.Components, &m.AuthorID, &m.Raw, &m.EditedAt, &m.ReadAt, &awaiting, &m.CreatedAt); err != nil {
		return err
	}
	m.Awaiting = awaiting != 0
	m.Unread = m.TokenID != "" && m.ReadAt == 0
	return nil
}

func scanMessages(rows *sql.Rows) ([]Message, error) {
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := scanMessage(rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func clampLimit(limit int) int {
	if limit <= 0 || limit > 500 {
		return 100
	}
	return limit
}

func ListMessagesByChannel(d *sql.DB, channelID string, limit int) ([]Message, error) {
	rows, err := d.Query(
		"SELECT "+messageCols+" FROM messages WHERE channel_id=? ORDER BY created_at DESC, id DESC LIMIT ?",
		channelID, clampLimit(limit))
	if err != nil {
		return nil, err
	}
	ms, err := scanMessages(rows)
	if err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return ms, nil
	}
	ids := make([]int64, len(ms))
	for i := range ms {
		ids[i] = ms[i].ID
	}
	byMsg, err := listAttachmentsByMessages(d, ids)
	if err != nil {
		return nil, err
	}
	for i := range ms {
		if as := byMsg[ms[i].ID]; len(as) > 0 {
			ms[i].Attachments = as
		}
	}
	return ms, nil
}

// GetMessage は ID で1件取得する。存在しなければ (nil, nil)。
// Discord 互換のメッセージ編集/削除で、対象が当該 Webhook 発かを検証するために使う。
func GetMessage(d *sql.DB, id int64) (*Message, error) {
	var m Message
	err := scanMessage(d.QueryRow("SELECT "+messageCols+" FROM messages WHERE id=?", id), &m)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var attachErr error
	m.Attachments, attachErr = ListAttachmentsByMessage(d, m.ID)
	if attachErr != nil {
		return nil, attachErr
	}
	return &m, nil
}

// GetMessageBySnowflake は Discord 互換 API の snowflake ID で1件取得する。
func GetMessageBySnowflake(d *sql.DB, id string) (*Message, error) {
	var m Message
	err := scanMessage(d.QueryRow("SELECT "+messageCols+" FROM messages WHERE snowflake=?", id), &m)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.Attachments, err = ListAttachmentsByMessage(d, m.ID)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateMessageBody は本文・embed・components を差し替える(Bot REST / interaction 用)。
// 送信者・添付・ID は保持し、edited_at を更新する。
func UpdateMessageBody(d *sql.DB, id int64, content, embeds, components, raw string, editedAt int64) error {
	if embeds == "" {
		embeds = "[]"
	}
	if components == "" {
		components = "[]"
	}
	_, err := d.Exec(
		"UPDATE messages SET content=?, embeds=?, components=?, raw=?, edited_at=?, awaiting=0 WHERE id=?",
		content, embeds, components, raw, editedAt, id)
	return err
}

// UpdateMessage は本文・embed・表示名・avatar・raw を上書きする(Discord の PATCH 相当)。
// created_at は据え置く(編集で並び順を変えない)。
func UpdateMessage(d *sql.DB, m Message) error {
	_, err := d.Exec(
		"UPDATE messages SET username=?, avatar=?, content=?, embeds=?, raw=?, awaiting=0 WHERE id=?",
		m.Username, m.Avatar, m.Content, m.Embeds, m.Raw, m.ID)
	return err
}

// UpdateMessageWithAttachments は本文等の更新と添付の保持・追加・削除を原子的に行う。
// keepIDs は更新後も残す、このメッセージに属する添付 ID の一覧である。
func UpdateMessageWithAttachments(d *sql.DB, m Message, keepIDs []int64, additions []Attachment) ([]Attachment, error) {
	tx, err := d.Begin()
	if err != nil {
		return nil, err
	}
	rollback := func(err error) ([]Attachment, error) {
		_ = tx.Rollback()
		return nil, err
	}
	if _, err := tx.Exec(
		"UPDATE messages SET username=?, avatar=?, content=?, embeds=?, raw=? WHERE id=?",
		m.Username, m.Avatar, m.Content, m.Embeds, m.Raw, m.ID); err != nil {
		return rollback(err)
	}
	if len(keepIDs) == 0 {
		if _, err := tx.Exec("DELETE FROM attachments WHERE message_id=?", m.ID); err != nil {
			return rollback(err)
		}
	} else {
		args := make([]any, 0, len(keepIDs)+1)
		args = append(args, m.ID)
		marks := make([]string, len(keepIDs))
		for i, id := range keepIDs {
			marks[i] = "?"
			args = append(args, id)
		}
		if _, err := tx.Exec("DELETE FROM attachments WHERE message_id=? AND id NOT IN ("+strings.Join(marks, ",")+")", args...); err != nil {
			return rollback(err)
		}
	}
	_, err = insertAttachments(tx, m.ID, additions)
	if err != nil {
		return rollback(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	kept, err := listAttachmentsByMessage(d, m.ID, false)
	if err != nil {
		return nil, err
	}
	return kept, nil
}

// ListAttachmentsByMessage は BLOB を除く表示用メタデータを返す。
func ListAttachmentsByMessage(d *sql.DB, messageID int64) ([]Attachment, error) {
	return listAttachmentsByMessage(d, messageID, false)
}

// listAttachmentsByMessages は複数メッセージの添付を1回の IN クエリで取得する。
// 添付の順序は各メッセージ内で id 昇順(従来の ListAttachmentsByMessage と同じ)。
func listAttachmentsByMessages(d *sql.DB, messageIDs []int64) (map[int64][]Attachment, error) {
	out := make(map[int64][]Attachment, len(messageIDs))
	if len(messageIDs) == 0 {
		return out, nil
	}
	marks := make([]string, len(messageIDs))
	args := make([]any, len(messageIDs))
	for i, id := range messageIDs {
		marks[i] = "?"
		args[i] = id
	}
	rows, err := d.Query(
		"SELECT id,public_id,message_id,filename,description,content_type,size,created_at FROM attachments WHERE message_id IN ("+strings.Join(marks, ",")+") ORDER BY id",
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.PublicID, &a.MessageID, &a.Filename, &a.Description, &a.ContentType, &a.Size, &a.CreatedAt); err != nil {
			return nil, err
		}
		out[a.MessageID] = append(out[a.MessageID], a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func listAttachmentsByMessage(d *sql.DB, messageID int64, withData bool) ([]Attachment, error) {
	cols := "id,public_id,message_id,filename,description,content_type,size,created_at"
	if withData {
		cols += ",data"
	}
	rows, err := d.Query("SELECT "+cols+" FROM attachments WHERE message_id=? ORDER BY id", messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		var a Attachment
		if withData {
			err = rows.Scan(&a.ID, &a.PublicID, &a.MessageID, &a.Filename, &a.Description, &a.ContentType, &a.Size, &a.CreatedAt, &a.Data)
		} else {
			err = rows.Scan(&a.ID, &a.PublicID, &a.MessageID, &a.Filename, &a.Description, &a.ContentType, &a.Size, &a.CreatedAt)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAttachment は管理 API の画像取得用に BLOB を含めて返す。
func GetAttachment(d *sql.DB, id int64) (*Attachment, error) {
	var a Attachment
	err := d.QueryRow("SELECT id,public_id,message_id,filename,description,content_type,size,created_at,data FROM attachments WHERE id=?", id).
		Scan(&a.ID, &a.PublicID, &a.MessageID, &a.Filename, &a.Description, &a.ContentType, &a.Size, &a.CreatedAt, &a.Data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// MarkMessageRead は未読のメッセージを既読にする。既に既読なら時刻は変えない。
func MarkMessageRead(d *sql.DB, id, at int64) error {
	_, err := d.Exec("UPDATE messages SET read_at=? WHERE id=? AND read_at=0", at, id)
	return err
}

// MarkChannelMessagesRead はチャンネル内の未読 Webhook メッセージを全て既読にする。
func MarkChannelMessagesRead(d *sql.DB, channelID string, at int64) error {
	_, err := d.Exec(
		"UPDATE messages SET read_at=? WHERE channel_id=? AND COALESCE(token_id,'')<>'' AND read_at=0",
		at, channelID)
	return err
}

// MarkMessageUnread はメッセージを未読に戻す(read_at=0)。冪等。
func MarkMessageUnread(d *sql.DB, id int64) error {
	_, err := d.Exec("UPDATE messages SET read_at=0 WHERE id=?", id)
	return err
}

// DeleteReadMessagesByChannel は「既読で未対応でない」メッセージだけを物理削除する。
// 既読の判定は未読の定義(unreadMessagePredicate)の否定に揃え、Bot 投稿や
// token_id が空の旧行も未読扱いされていなければ削除対象にする。
// 添付は FK cascade で消える。削除件数を返す。
func DeleteReadMessagesByChannel(d *sql.DB, channelID string) (int64, error) {
	res, err := d.Exec(
		"DELETE FROM messages WHERE channel_id=? AND COALESCE(awaiting,0) = 0 AND NOT ("+unreadMessagePredicate+")",
		channelID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func DeleteMessage(d *sql.DB, id int64) error {
	_, err := d.Exec("DELETE FROM messages WHERE id=?", id)
	return err
}

// ClearMessagesByChannel はチャンネル内の全メッセージを削除する。
func ClearMessagesByChannel(d *sql.DB, channelID string) error {
	_, err := d.Exec("DELETE FROM messages WHERE channel_id=?", channelID)
	return err
}

// PruneMessages は最新 keep 件だけ残して古いものを削除する(チャンネル横断の総量上限)。
func PruneMessages(d *sql.DB, keep int) error {
	if keep <= 0 {
		return nil
	}
	_, err := d.Exec(
		`DELETE FROM messages WHERE id NOT IN (SELECT id FROM messages ORDER BY created_at DESC, id DESC LIMIT ?)`,
		keep)
	return err
}
