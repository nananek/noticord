package db

import (
	"database/sql"
	"strconv"
	"time"

	"noticord/internal/snowflake"
)

// BotIdentity は Discord 互換 API で使う固定の snowflake ID 群。
// 初回起動時に生成し、config テーブルへ永続化する。
type BotIdentity struct {
	ApplicationID string
	BotUserID     string
	GuildID       string
	OwnerID       string
	DMChannelID   string
}

// EnsureBotIdentity は application / bot user / guild / owner の ID を
// 無ければ生成して永続化し、現在の値を返す。bot user ID は application ID と同じ。
func EnsureBotIdentity(d *sql.DB) (BotIdentity, error) {
	tx, err := d.Begin()
	if err != nil {
		return BotIdentity{}, err
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('bot_application_id',?)", snowflake.Next()); err != nil {
		tx.Rollback()
		return BotIdentity{}, err
	}
	var appID string
	if err := tx.QueryRow("SELECT value FROM config WHERE key='bot_application_id'").Scan(&appID); err != nil {
		tx.Rollback()
		return BotIdentity{}, err
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('bot_user_id',?)", appID); err != nil {
		tx.Rollback()
		return BotIdentity{}, err
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('bot_guild_id',?)", snowflake.Next()); err != nil {
		tx.Rollback()
		return BotIdentity{}, err
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO config(key,value) VALUES('bot_owner_id',?)", snowflake.Next()); err != nil {
		tx.Rollback()
		return BotIdentity{}, err
	}
	if err := tx.Commit(); err != nil {
		return BotIdentity{}, err
	}
	return LoadBotIdentity(d)
}

// LoadBotIdentity は永続化済みの ID 群を読み出す。
func LoadBotIdentity(d *sql.DB) (BotIdentity, error) {
	var id BotIdentity
	var err error
	if id.ApplicationID, err = GetConfig(d, "bot_application_id"); err != nil {
		return id, err
	}
	if id.BotUserID, err = GetConfig(d, "bot_user_id"); err != nil {
		return id, err
	}
	if id.GuildID, err = GetConfig(d, "bot_guild_id"); err != nil {
		return id, err
	}
	if id.OwnerID, err = GetConfig(d, "bot_owner_id"); err != nil {
		return id, err
	}
	if id.DMChannelID, err = GetConfig(d, "bot_dm_channel_id"); err != nil {
		return id, err
	}
	if id.BotUserID == "" {
		id.BotUserID = id.ApplicationID
	}
	return id, nil
}

// EnsureBotDMChannel は Bot との DM 用チャンネルを1つ用意して返す。
// 実体は channels テーブルの通常チャンネルで、ID を config に保持する。
func EnsureBotDMChannel(d *sql.DB) (Channel, error) {
	if id, err := GetConfig(d, "bot_dm_channel_id"); err != nil {
		return Channel{}, err
	} else if id != "" {
		ch, err := GetChannel(d, id)
		if err != nil {
			return Channel{}, err
		}
		if ch != nil {
			return *ch, nil
		}
	}
	tx, err := d.Begin()
	if err != nil {
		return Channel{}, err
	}
	var id string
	err = tx.QueryRow("SELECT value FROM config WHERE key='bot_dm_channel_id'").Scan(&id)
	if err == nil && id != "" {
		tx.Rollback()
		ch, err := GetChannel(d, id)
		if err != nil || ch == nil {
			// config に残骸がある場合は作り直す。
			return createBotDMChannel(d)
		}
		return *ch, nil
	}
	var pos int
	_ = tx.QueryRow("SELECT COALESCE(MAX(position),-1)+1 FROM channels").Scan(&pos)
	ch := Channel{
		ID: snowflake.Next(), Name: "dm", Position: pos,
		Notify: true, Sound: true, Badge: true, CreatedAt: time.Now().Unix(),
	}
	if _, err := tx.Exec("INSERT INTO channels(id,name,topic,position,group_id,notify,sound,badge,created_at) VALUES(?,?,?,?,NULL,1,1,1,?)",
		ch.ID, ch.Name, ch.Topic, ch.Position, ch.CreatedAt); err != nil {
		tx.Rollback()
		return Channel{}, err
	}
	if _, err := tx.Exec("INSERT INTO config(key,value) VALUES('bot_dm_channel_id',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", ch.ID); err != nil {
		tx.Rollback()
		return Channel{}, err
	}
	if err := tx.Commit(); err != nil {
		return Channel{}, err
	}
	return ch, nil
}

func createBotDMChannel(d *sql.DB) (Channel, error) {
	if _, err := d.Exec("DELETE FROM config WHERE key='bot_dm_channel_id'"); err != nil {
		return Channel{}, err
	}
	return EnsureBotDMChannel(d)
}

// ---- Bots ----

// Bot は Discord 互換 API の Bot 1 つ。ID は snowflake で、
// application ID と bot user ID の両方に同じ値を使う。
type Bot struct {
	ID            string
	Name          string
	TokenHash     string
	TokenIssuedAt int64
	IsDefault     bool
	CreatedAt     int64
}

const botCols = "id,name,token_hash,token_issued_at,is_default,created_at"

func scanBot(s interface{ Scan(...any) error }) (*Bot, error) {
	var b Bot
	var isDefault int
	err := s.Scan(&b.ID, &b.Name, &b.TokenHash, &b.TokenIssuedAt, &isDefault, &b.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.IsDefault = isDefault != 0
	return &b, nil
}

// EnsureDefaultBot は旧バージョンの単一 Bot 設定を「既定の Bot」として一度だけ移行する。
// 旧 config(bot_token_hash / bot_token_issued_at)のトークンはそのまま使えるよう
// ハッシュを引き継ぎ、application ID を既定の Bot の ID にする。
func EnsureDefaultBot(d *sql.DB) (*Bot, error) {
	if v, err := GetConfig(d, "bot_default_initialized"); err != nil {
		return nil, err
	} else if v == "1" {
		return GetDefaultBot(d)
	}
	id, err := LoadBotIdentity(d)
	if err != nil {
		return nil, err
	}
	tx, err := d.Begin()
	if err != nil {
		return nil, err
	}
	rollback := func(err error) (*Bot, error) {
		_ = tx.Rollback()
		return nil, err
	}
	legacyHash, legacyIssued, err := legacyBotToken(tx)
	if err != nil {
		return rollback(err)
	}
	existing, err := scanBot(tx.QueryRow("SELECT " + botCols + " FROM bots WHERE is_default=1 LIMIT 1"))
	if err != nil {
		return rollback(err)
	}
	if existing == nil {
		if _, err := tx.Exec(
			"INSERT INTO bots(id,name,token_hash,token_issued_at,is_default,created_at) VALUES(?,?,?,?,1,?)",
			id.ApplicationID, "noticord", legacyHash, legacyIssued, time.Now().Unix()); err != nil {
			return rollback(err)
		}
	} else if existing.TokenHash == "" && legacyHash != "" {
		if _, err := tx.Exec(
			"UPDATE bots SET token_hash=?, token_issued_at=? WHERE id=?",
			legacyHash, legacyIssued, existing.ID); err != nil {
			return rollback(err)
		}
	}
	if _, err := tx.Exec("DELETE FROM config WHERE key IN ('bot_token_hash','bot_token_issued_at')"); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec("INSERT INTO config(key,value) VALUES('bot_default_initialized','1') ON CONFLICT(key) DO UPDATE SET value=excluded.value"); err != nil {
		return rollback(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return GetDefaultBot(d)
}

func legacyBotToken(tx *sql.Tx) (string, int64, error) {
	var hash string
	if err := tx.QueryRow("SELECT value FROM config WHERE key='bot_token_hash'").Scan(&hash); err != nil && err != sql.ErrNoRows {
		return "", 0, err
	}
	var raw string
	if err := tx.QueryRow("SELECT value FROM config WHERE key='bot_token_issued_at'").Scan(&raw); err != nil && err != sql.ErrNoRows {
		return "", 0, err
	}
	var issued int64
	if raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			issued = n
		}
	}
	return hash, issued, nil
}

func GetDefaultBot(d *sql.DB) (*Bot, error) {
	return scanBot(d.QueryRow("SELECT " + botCols + " FROM bots WHERE is_default=1 LIMIT 1"))
}

func GetBot(d *sql.DB, id string) (*Bot, error) {
	if id == "" {
		return nil, nil
	}
	return scanBot(d.QueryRow("SELECT "+botCols+" FROM bots WHERE id=?", id))
}

// GetBotByTokenHash はトークンのハッシュから Bot を引く。空ハッシュでは何も返さない。
func GetBotByTokenHash(d *sql.DB, tokenHash string) (*Bot, error) {
	if tokenHash == "" {
		return nil, nil
	}
	return scanBot(d.QueryRow("SELECT "+botCols+" FROM bots WHERE token_hash=? AND token_hash<>'' LIMIT 1", tokenHash))
}

func ListBots(d *sql.DB) ([]Bot, error) {
	rows, err := d.Query("SELECT " + botCols + " FROM bots ORDER BY is_default DESC, created_at ASC, id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Bot, 0)
	for rows.Next() {
		b, err := scanBot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func CreateBot(d *sql.DB, name, tokenHash string, issuedAt, createdAt int64) (*Bot, error) {
	id := snowflake.Next()
	if _, err := d.Exec(
		"INSERT INTO bots(id,name,token_hash,token_issued_at,is_default,created_at) VALUES(?,?,?,?,0,?)",
		id, name, tokenHash, issuedAt, createdAt); err != nil {
		return nil, err
	}
	return GetBot(d, id)
}

func RenameBot(d *sql.DB, id, name string) error {
	_, err := d.Exec("UPDATE bots SET name=? WHERE id=?", name, id)
	return err
}

func SetBotTokenHashByID(d *sql.DB, id, hash string, issuedAt int64) error {
	_, err := d.Exec("UPDATE bots SET token_hash=?, token_issued_at=? WHERE id=?", hash, issuedAt, id)
	return err
}

func DeleteBot(d *sql.DB, id string) error {
	_, err := d.Exec("DELETE FROM bots WHERE id=?", id)
	return err
}

// ---- 既定の Bot のトークン(旧 API 互換の入口) ----

func SetBotTokenHash(d *sql.DB, hash string, issuedAt int64) error {
	id, err := LoadBotIdentity(d)
	if err != nil {
		return err
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	res, err := tx.Exec("UPDATE bots SET token_hash=?, token_issued_at=? WHERE is_default=1", hash, issuedAt)
	if err != nil {
		tx.Rollback()
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.Exec(
			"INSERT INTO bots(id,name,token_hash,token_issued_at,is_default,created_at) VALUES(?,?,?,?,1,?)",
			id.ApplicationID, "noticord", hash, issuedAt, time.Now().Unix()); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func ClearBotToken(d *sql.DB) error {
	_, err := d.Exec("UPDATE bots SET token_hash='', token_issued_at=0 WHERE is_default=1")
	return err
}

func BotTokenHash(d *sql.DB) (string, error) {
	b, err := GetDefaultBot(d)
	if err != nil || b == nil {
		return "", err
	}
	return b.TokenHash, nil
}

func BotTokenIssuedAt(d *sql.DB) (int64, error) {
	b, err := GetDefaultBot(d)
	if err != nil || b == nil {
		return 0, err
	}
	return b.TokenIssuedAt, nil
}

// ---- Interactions ----

// Interaction は PWA のコンポーネント操作で作る interaction レコード。
// TokenHash は callback / followup 用トークンの SHA-256。平文は保存しない。
// ComponentType は操作したコンポーネント(2=ボタン, 3=文字列セレクト)、
// Values はセレクトで選んだ値の JSON 配列。
type Interaction struct {
	ID                string
	TokenHash         string
	ApplicationID     string
	GuildID           string
	ChannelID         string
	MessageID         int64
	UserID            string
	CustomID          string
	ComponentType     int
	Values            string
	Status            string
	ResponseType      int
	ResponseData      string
	OriginalMessageID int64
	CreatedAt         int64
	ExpiresAt         int64
	OriginClient      string
}

func (i *Interaction) normalizeComponent() {
	if i.ComponentType == 0 {
		i.ComponentType = 2
	}
	if i.Values == "" {
		i.Values = "[]"
	}
}

func CreateInteraction(d *sql.DB, i Interaction) error {
	i.normalizeComponent()
	_, err := d.Exec(`INSERT INTO bot_interactions(
		id,token_hash,application_id,guild_id,channel_id,message_id,user_id,custom_id,component_type,"values",
		status,response_type,response_data,original_message_id,created_at,expires_at,origin_client)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		i.ID, i.TokenHash, i.ApplicationID, i.GuildID, i.ChannelID, i.MessageID, i.UserID, i.CustomID, i.ComponentType, i.Values,
		i.Status, i.ResponseType, i.ResponseData, i.OriginalMessageID, i.CreatedAt, i.ExpiresAt, i.OriginClient)
	return err
}

const interactionCols = `id,token_hash,application_id,guild_id,channel_id,message_id,user_id,custom_id,component_type,"values",
	status,response_type,response_data,original_message_id,created_at,expires_at,origin_client`

func scanInteraction(s interface{ Scan(...any) error }) (*Interaction, error) {
	var i Interaction
	err := s.Scan(&i.ID, &i.TokenHash, &i.ApplicationID, &i.GuildID, &i.ChannelID, &i.MessageID, &i.UserID, &i.CustomID,
		&i.ComponentType, &i.Values,
		&i.Status, &i.ResponseType, &i.ResponseData, &i.OriginalMessageID, &i.CreatedAt, &i.ExpiresAt, &i.OriginClient)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	i.normalizeComponent()
	return &i, nil
}

func GetInteraction(d *sql.DB, id string) (*Interaction, error) {
	return scanInteraction(d.QueryRow("SELECT "+interactionCols+" FROM bot_interactions WHERE id=?", id))
}

func GetInteractionByTokenHash(d *sql.DB, tokenHash, applicationID string) (*Interaction, error) {
	return scanInteraction(d.QueryRow(
		"SELECT "+interactionCols+" FROM bot_interactions WHERE token_hash=? AND application_id=? ORDER BY created_at DESC LIMIT 1",
		tokenHash, applicationID))
}

func UpdateInteractionResponse(d *sql.DB, id, status string, responseType int, responseData string, originalMessageID int64) error {
	_, err := d.Exec(
		"UPDATE bot_interactions SET status=?, response_type=?, response_data=?, original_message_id=? WHERE id=?",
		status, responseType, responseData, originalMessageID, id)
	return err
}

func SetInteractionOriginal(d *sql.DB, id string, originalMessageID int64) error {
	_, err := d.Exec("UPDATE bot_interactions SET original_message_id=? WHERE id=?", originalMessageID, id)
	return err
}

func SetInteractionStatus(d *sql.DB, id, status string) error {
	_, err := d.Exec("UPDATE bot_interactions SET status=? WHERE id=?", status, id)
	return err
}

// ClaimModalInteraction はモーダル表示済みの interaction を送信済みへ原子的に
// 遷移させる。既に送信済み・別状態の場合は false を返す（二重送信の防止）。
func ClaimModalInteraction(d *sql.DB, id string) (bool, error) {
	res, err := d.Exec("UPDATE bot_interactions SET status='modal_submitted' WHERE id=? AND status='modal'", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func DeleteInteraction(d *sql.DB, id string) error {
	_, err := d.Exec("DELETE FROM bot_interactions WHERE id=?", id)
	return err
}

func PruneExpiredInteractions(d *sql.DB, now int64) error {
	_, err := d.Exec("DELETE FROM bot_interactions WHERE expires_at < ?", now)
	return err
}
