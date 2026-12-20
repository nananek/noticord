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

// ---- Bot トークン ----

func SetBotTokenHash(d *sql.DB, hash string, issuedAt int64) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO config(key,value) VALUES('bot_token_hash',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", hash); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec("INSERT INTO config(key,value) VALUES('bot_token_issued_at',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", strconv.FormatInt(issuedAt, 10)); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func ClearBotToken(d *sql.DB) error {
	if _, err := d.Exec("DELETE FROM config WHERE key IN ('bot_token_hash','bot_token_issued_at')"); err != nil {
		return err
	}
	return nil
}

func BotTokenHash(d *sql.DB) (string, error) {
	return GetConfig(d, "bot_token_hash")
}

func BotTokenIssuedAt(d *sql.DB) (int64, error) {
	v, err := GetConfig(d, "bot_token_issued_at")
	if err != nil || v == "" {
		return 0, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, nil
	}
	return n, nil
}

// ---- Interactions ----

// Interaction は PWA のボタン押下で作る interaction レコード。
// TokenHash は callback / followup 用トークンの SHA-256。平文は保存しない。
type Interaction struct {
	ID                string
	TokenHash         string
	ApplicationID     string
	GuildID           string
	ChannelID         string
	MessageID         int64
	UserID            string
	CustomID          string
	Status            string
	ResponseType      int
	ResponseData      string
	OriginalMessageID int64
	CreatedAt         int64
	ExpiresAt         int64
}

func CreateInteraction(d *sql.DB, i Interaction) error {
	_, err := d.Exec(`INSERT INTO bot_interactions(
		id,token_hash,application_id,guild_id,channel_id,message_id,user_id,custom_id,
		status,response_type,response_data,original_message_id,created_at,expires_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		i.ID, i.TokenHash, i.ApplicationID, i.GuildID, i.ChannelID, i.MessageID, i.UserID, i.CustomID,
		i.Status, i.ResponseType, i.ResponseData, i.OriginalMessageID, i.CreatedAt, i.ExpiresAt)
	return err
}

const interactionCols = `id,token_hash,application_id,guild_id,channel_id,message_id,user_id,custom_id,
	status,response_type,response_data,original_message_id,created_at,expires_at`

func scanInteraction(s interface{ Scan(...any) error }) (*Interaction, error) {
	var i Interaction
	err := s.Scan(&i.ID, &i.TokenHash, &i.ApplicationID, &i.GuildID, &i.ChannelID, &i.MessageID, &i.UserID, &i.CustomID,
		&i.Status, &i.ResponseType, &i.ResponseData, &i.OriginalMessageID, &i.CreatedAt, &i.ExpiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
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

func DeleteInteraction(d *sql.DB, id string) error {
	_, err := d.Exec("DELETE FROM bot_interactions WHERE id=?", id)
	return err
}

func PruneExpiredInteractions(d *sql.DB, now int64) error {
	_, err := d.Exec("DELETE FROM bot_interactions WHERE expires_at < ?", now)
	return err
}
