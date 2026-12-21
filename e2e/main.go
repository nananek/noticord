// Command e2e-bot は、無改造の discordgo を noticord に接続する
// E2E ハーネスです。Bot REST・Gateway・interaction の流れを実際に
// 動かして確かめます。手順は e2e/README.md を見てください。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

var failures int

func check(name string, ok bool, detail string) {
	if ok {
		fmt.Printf("PASS %s\n", name)
	} else {
		failures++
		fmt.Printf("FAIL %s: %s\n", name, detail)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	base := strings.TrimSuffix(env("E2E_BASE_URL", "http://127.0.0.1:18099"), "/")
	token := os.Getenv("E2E_BOT_TOKEN")
	ownerUser := env("E2E_OWNER_USER", "e2e-owner")
	ownerPass := env("E2E_OWNER_PASSWORD", "e2e-password")
	if token == "" {
		fmt.Println("FAIL E2E_BOT_TOKEN が未設定です")
		os.Exit(1)
	}

	// discordgo の接続先を noticord に向ける。ライブラリ自体は無改造で、
	// 公開されているエンドポイント変数だけを使う。
	api := base + "/api/v10/"
	discordgo.EndpointAPI = api
	discordgo.EndpointGateway = api + "gateway"
	discordgo.EndpointGatewayBot = discordgo.EndpointGateway + "/bot"
	discordgo.EndpointGuilds = api + "guilds/"
	discordgo.EndpointChannels = api + "channels/"
	discordgo.EndpointUsers = api + "users/"
	discordgo.EndpointWebhooks = api + "webhooks/"

	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		fmt.Println("FAIL session:", err)
		os.Exit(1)
	}
	dg.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages
	dg.LogLevel = discordgo.LogWarning

	readyCh := make(chan *discordgo.Ready, 1)
	dg.AddHandler(func(_ *discordgo.Session, r *discordgo.Ready) {
		select {
		case readyCh <- r:
		default:
		}
	})
	interCh := make(chan *discordgo.InteractionCreate, 1)
	dg.AddHandler(func(_ *discordgo.Session, i *discordgo.InteractionCreate) {
		select {
		case interCh <- i:
		default:
		}
	})

	// 1. Gateway 接続と READY
	if err := dg.Open(); err != nil {
		check("gateway open", false, err.Error())
		os.Exit(1)
	}
	defer dg.Close()
	var ready *discordgo.Ready
	select {
	case ready = <-readyCh:
		check("gateway READY", true, "")
	case <-time.After(20 * time.Second):
		check("gateway READY", false, "timeout")
		os.Exit(1)
	}
	if ready.User != nil {
		fmt.Printf("     bot user: %s (id=%s)\n", ready.User.Username, ready.User.ID)
	}

	// 2. REST: users/@me
	me, err := dg.User("@me")
	check("REST GET users/@me", err == nil && me != nil && me.Username != "", fmt.Sprint(err))

	// 3. REST: ギルドとチャンネルの取得
	var channelID string
	if len(ready.Guilds) > 0 {
		channels, err := dg.GuildChannels(ready.Guilds[0].ID)
		check("REST GET guilds/{id}/channels", err == nil && len(channels) > 0, fmt.Sprint(err))
		for _, ch := range channels {
			if ch.Type == discordgo.ChannelTypeGuildText {
				channelID = ch.ID
				break
			}
		}
	}
	if channelID == "" {
		channelID = os.Getenv("E2E_CHANNEL_ID")
	}
	if channelID == "" {
		check("channel discovery", false, "テキストチャンネルが見つかりません")
		os.Exit(1)
	}
	fmt.Printf("     channel: %s\n", channelID)

	// 4. REST: ボタン付きメッセージの送信
	msg, err := dg.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content: "e2e: discordgo からの送信です",
		Components: []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label:    "E2E ボタン",
						Style:    discordgo.PrimaryButton,
						CustomID: "e2e_btn",
					},
				},
			},
		},
	})
	check("REST POST channels/{id}/messages", err == nil && msg != nil && msg.ID != "", fmt.Sprint(err))
	if err != nil {
		os.Exit(1)
	}

	// 5. オーナーとしてボタンを押す(管理 API)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 15 * time.Second}
	loginBody, _ := json.Marshal(map[string]string{"username": ownerUser, "password": ownerPass})
	resp, err := client.Post(base+"/api/login", "application/json", bytes.NewReader(loginBody))
	check("owner login", err == nil && resp != nil && resp.StatusCode == http.StatusOK, fmt.Sprint(err))
	if resp != nil {
		resp.Body.Close()
	}
	interactBody, _ := json.Marshal(map[string]string{"custom_id": "e2e_btn"})
	resp, err = client.Post(base+"/api/messages/"+msg.ID+"/interact", "application/json", bytes.NewReader(interactBody))
	interactOK := err == nil && resp != nil && resp.StatusCode == http.StatusOK
	detail := fmt.Sprint(err)
	if resp != nil {
		detail = resp.Status
		resp.Body.Close()
	}
	check("POST /api/messages/{id}/interact", interactOK, detail)

	// 6. Gateway: INTERACTION_CREATE の受信
	var inter *discordgo.InteractionCreate
	select {
	case inter = <-interCh:
		data := inter.MessageComponentData()
		check("gateway INTERACTION_CREATE", inter.Type == discordgo.InteractionMessageComponent && data.CustomID == "e2e_btn",
			fmt.Sprintf("type=%v", inter.Type))
	case <-time.After(20 * time.Second):
		check("gateway INTERACTION_CREATE", false, "timeout")
		os.Exit(1)
	}

	// 7. REST: interaction callback(type 4)で応答する
	err = dg.InteractionRespond(inter.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: "e2e-ack"},
	})
	check("REST POST interactions/{id}/{token}/callback", err == nil, fmt.Sprint(err))

	// 8. REST: followup メッセージ
	_, err = dg.FollowupMessageCreate(inter.Interaction, true, &discordgo.WebhookParams{
		Content: "e2e-followup",
	})
	check("REST POST webhooks/{id}/{token} (followup)", err == nil, fmt.Sprint(err))

	// 9. 応答がチャンネルに届いたことを REST で確認する
	foundAck, foundFollowup := false, false
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && !(foundAck && foundFollowup) {
		messages, err := dg.ChannelMessages(channelID, 20, "", "", "")
		if err == nil {
			for _, m := range messages {
				if strings.Contains(m.Content, "e2e-ack") {
					foundAck = true
				}
				if strings.Contains(m.Content, "e2e-followup") {
					foundFollowup = true
				}
			}
		}
		if !(foundAck && foundFollowup) {
			time.Sleep(time.Second)
		}
	}
	check("callback response visible in channel", foundAck, "e2e-ack が見つかりません")
	check("followup visible in channel", foundFollowup, "e2e-followup が見つかりません")

	if failures > 0 {
		fmt.Printf("RESULT: %d 件失敗\n", failures)
		os.Exit(1)
	}
	fmt.Println("RESULT: すべて成功")
}
