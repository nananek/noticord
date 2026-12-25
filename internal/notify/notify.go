// Package notify は保存済みメッセージの通知を Web Push と FCM へ
// ファンアウトする。Webhook 受信と Bot 投稿の両方から使う。
package notify

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"time"

	"noticord/internal/db"
	"noticord/internal/fcm"
	"noticord/internal/push"
)

// Sender は通知の送信先と結果のログ設定をまとめたもの。
type Sender struct {
	DB    *sql.DB
	FCM   *fcm.Sender // FCM が無効な構成では nil
	Debug bool
}

func (s Sender) debugf(format string, args ...any) {
	if !s.Debug {
		return
	}
	// 外部由来の文字列(チャンネル名・Webhook名・通知タイトル等)が
	// ログに改行・制御文字を注入する(ログインジェクション)のを防ぐため、
	// 文字列引数を strconv.Quote でクォート・エスケープしてからフォーマットする。
	// 呼び出し側の対応する書式指定子は %s にしておくこと(値はクォート済み)。
	clean := make([]any, len(args))
	for i, a := range args {
		if v, ok := a.(string); ok {
			clean[i] = strconv.Quote(v)
		} else {
			clean[i] = a
		}
	}
	log.Printf("[debug] "+format, clean...)
}

// Send は 1 件の通知をすべての購読(Web Push)と登録端末(FCM)へ送る。
// Web Push が送れない構成・障害でも FCM は試み、逆に FCM の失敗で
// Web Push が止まることもない。
func (s Sender) Send(n push.Notification) {
	s.fanoutWebPush(n)
	s.fanoutFCM(n)
}

// fanoutWebPush は全購読へ Web Push を送り、失効した購読(404/410)を削除する。
func (s Sender) fanoutWebPush(n push.Notification) {
	v, err := db.LoadVAPID(s.DB)
	if err != nil || v.Public == "" || v.Private == "" {
		log.Printf("vapid not ready, skip push: %v", err)
		return
	}
	subs, err := db.ListSubscriptions(s.DB)
	if err != nil {
		log.Printf("list subscriptions: %v", err)
		return
	}
	s.debugf("fanout to %d subscription(s)", len(subs))
	// 購読へは並列に送る。各送信は push.Timeout で打ち切られるので、応答しない購読が
	// あっても Webhook への応答が保留されるのは最大でもその程度に収まる。
	for _, res := range push.New(v, s.Debug).SendAll(subs, n) {
		sub, status, err := res.Sub, res.Status, res.Err
		host := push.EndpointHost(sub.Endpoint)
		if err != nil {
			// エラーは常時出す。送信先ホスト(apple/fcm 等)を添える。
			log.Printf("push send error host=%s id=%d err=%v", host, sub.ID, err)
			continue
		}
		// 送信先ホストとプッシュサービスの返却ステータスを記録する。
		// 2xx 以外(特に 4xx)が iPhone だけ届かない原因の手がかりになる。
		s.debugf("push sent host=%s id=%d status=%d", host, sub.ID, status)
		if status == http.StatusNotFound || status == http.StatusGone {
			_ = db.DeleteSubscriptionByEndpoint(s.DB, sub.Endpoint)
			log.Printf("pruned expired subscription host=%s id=%d (status=%d)", host, sub.ID, status)
		} else if status >= 400 {
			// 失効以外の拒否(例: 4xx/5xx)は常時警告する。
			log.Printf("push rejected host=%s id=%d status=%d", host, sub.ID, status)
		}
	}
}

// fanoutFCM は登録済み端末へ FCM を送る。FCM が無効な構成では Sender が
// nil のため何もしない。失効したトークン(UNREGISTERED)は登録から掃除する。
// 通知は data-only で送り、端末側でローカル通知として表示・既読時に取り消す。
// 表示中の通知は端末・チャンネル単位で DB に記録し、既読時の取り消し先にする。
func (s Sender) fanoutFCM(n push.Notification) {
	if s.FCM == nil {
		return
	}
	regs, err := db.ListFCMTokens(s.DB)
	if err != nil {
		log.Printf("list fcm tokens: %v", err)
		return
	}
	if len(regs) == 0 {
		return
	}
	tokens := make([]string, 0, len(regs))
	byToken := make(map[string]db.FCMToken, len(regs))
	for _, reg := range regs {
		tokens = append(tokens, reg.Token)
		byToken[reg.Token] = reg
	}
	data := map[string]string{"type": "message"}
	if n.URL != "" {
		data["url"] = n.URL
	}
	if n.Tag != "" {
		data["tag"] = n.Tag
	}
	if n.ChannelID != "" {
		data["channel_id"] = n.ChannelID
	}
	s.debugf("fanout fcm to %d device(s)", len(tokens))
	for _, res := range s.FCM.Send(context.Background(), tokens, fcm.Message{
		Title:    n.Title,
		Body:     n.Body,
		Data:     data,
		DataOnly: true,
	}) {
		if res.Unregistered {
			_ = db.DeleteFCMTokenByValue(s.DB, res.Token)
			log.Printf("pruned unregistered fcm token (status=%d)", res.Status)
			continue
		}
		if res.Err != nil {
			log.Printf("fcm send error: %v", res.Err)
			continue
		}
		s.debugf("fcm sent status=%d", res.Status)
		if n.ChannelID == "" {
			continue
		}
		if reg, ok := byToken[res.Token]; ok {
			if err := db.UpsertActiveNotification(s.DB, reg.DeviceTokenID, n.ChannelID, time.Now()); err != nil {
				log.Printf("record active notification: %v", err)
			}
		}
	}
}

// DismissChannel はチャンネルが既読になったとき、表示中の FCM 通知を
// 端末側で取り消すよう data-only メッセージを送り、管理行を消す。
// FCM が無効な構成では管理行のクリアだけを行う。
func (s Sender) DismissChannel(ctx context.Context, channelID string) {
	if channelID == "" {
		return
	}
	regs, err := db.ListActiveNotificationTokens(s.DB, channelID)
	if err != nil {
		log.Printf("list active notifications: %v", err)
	}
	if err := db.DeleteActiveNotificationsByChannel(s.DB, channelID); err != nil {
		log.Printf("delete active notifications: %v", err)
	}
	if s.FCM == nil || len(regs) == 0 {
		return
	}
	tokens := make([]string, 0, len(regs))
	for _, reg := range regs {
		tokens = append(tokens, reg.Token)
	}
	s.debugf("dismiss fcm notifications for %d device(s)", len(tokens))
	data := map[string]string{
		"type":       "dismiss",
		"channel_id": channelID,
		"url":        "/?c=" + channelID,
	}
	for _, res := range s.FCM.Send(ctx, tokens, fcm.Message{DataOnly: true, Data: data}) {
		if res.Unregistered {
			_ = db.DeleteFCMTokenByValue(s.DB, res.Token)
			log.Printf("pruned unregistered fcm token (status=%d)", res.Status)
			continue
		}
		if res.Err != nil {
			log.Printf("fcm dismiss error: %v", res.Err)
			continue
		}
		s.debugf("fcm dismissed status=%d", res.Status)
	}
}
