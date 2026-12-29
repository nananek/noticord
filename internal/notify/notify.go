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
// data-only 対応端末には data-only で送り、送信中に既読が進んでいた場合は
// 表示せず取り消しを送る。従来端末には通知ペイロードのまま送る。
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
	gen := n.ReadGeneration
	if n.ChannelID != "" && !n.ReadGenerationSet {
		if gen, err = db.GetChannelReadGeneration(s.DB, n.ChannelID); err != nil {
			log.Printf("get channel read generation: %v", err)
			return
		}
	}
	data := map[string]string{"type": "message"}
	if n.Title != "" {
		data["title"] = n.Title
	}
	if n.Body != "" {
		data["body"] = n.Body
	}
	if n.URL != "" {
		data["url"] = n.URL
	}
	if n.Tag != "" {
		data["tag"] = n.Tag
	}
	if n.ChannelID != "" {
		data["channel_id"] = n.ChannelID
	}
	if n.MessageID != "" {
		data["message_id"] = n.MessageID
	}
	byToken := make(map[string]db.FCMToken, len(regs))
	dataOnlyTokens := make([]string, 0, len(regs))
	legacyTokens := make([]string, 0, len(regs))
	for _, reg := range regs {
		byToken[reg.Token] = reg
		if reg.DataOnly {
			dataOnlyTokens = append(dataOnlyTokens, reg.Token)
		} else {
			legacyTokens = append(legacyTokens, reg.Token)
		}
	}
	if len(dataOnlyTokens) > 0 {
		s.debugf("fanout data-only fcm to %d device(s)", len(dataOnlyTokens))
		var dismiss []db.FCMToken
		for _, res := range s.FCM.Send(context.Background(), dataOnlyTokens, fcm.Message{
			Title:       n.Title,
			Body:        n.Body,
			Data:        data,
			DataOnly:    true,
			CollapseKey: n.ChannelID,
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
			reg, ok := byToken[res.Token]
			if !ok {
				continue
			}
			recorded, err := db.RecordActiveNotificationIfCurrent(
				s.DB, reg.DeviceTokenID, reg.Token, n.ChannelID, gen, time.Now())
			if err != nil {
				log.Printf("record active notification: %v", err)
				dismiss = append(dismiss, reg)
				continue
			}
			if !recorded {
				// 送信中に既読が進んだ(またはトークンが入れ替わった)ので、
				// 表示中の通知を取り消して管理行を残さない。
				dismiss = append(dismiss, reg)
			}
		}
		if len(dismiss) > 0 && n.ChannelID != "" {
			failed := s.sendDismiss(context.Background(), n.ChannelID, dismiss)
			for _, reg := range failed {
				// 取り消しにも失敗した端末は管理行を残し、次の既読で再試行する。
				if err := db.UpsertActiveNotification(s.DB, reg.DeviceTokenID, n.ChannelID, time.Now()); err != nil {
					log.Printf("record active notification for retry: %v", err)
				}
			}
		}
	}
	if len(legacyTokens) > 0 {
		s.debugf("fanout legacy fcm to %d device(s)", len(legacyTokens))
		legacyData := map[string]string{}
		for k, v := range data {
			if k == "type" {
				continue
			}
			legacyData[k] = v
		}
		for _, res := range s.FCM.Send(context.Background(), legacyTokens, fcm.Message{
			Title:       n.Title,
			Body:        n.Body,
			Data:        legacyData,
			CollapseKey: n.ChannelID,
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
		}
	}
}

// DismissChannel はチャンネルが既読になったとき、表示中の FCM 通知を
// 端末側で取り消すよう data-only メッセージを送る。取り消しに成功した端末
// (または失効トークン)の管理行だけを消し、失敗した端末は次回再試行できる
// よう残す。
func (s Sender) DismissChannel(ctx context.Context, channelID string) {
	if channelID == "" {
		return
	}
	if _, err := db.BumpChannelReadGeneration(s.DB, channelID, time.Now()); err != nil {
		log.Printf("bump channel read generation: %v", err)
	}
	regs, err := db.ListActiveNotificationTokens(s.DB, channelID)
	if err != nil {
		log.Printf("list active notifications: %v", err)
	}
	if s.FCM == nil {
		if err := db.DeleteActiveNotificationsByChannel(s.DB, channelID); err != nil {
			log.Printf("delete active notifications: %v", err)
		}
		return
	}
	if len(regs) == 0 {
		return
	}
	// 失敗した端末の管理行は残るため、次の既読で再試行できる。
	_ = s.sendDismiss(ctx, channelID, regs)
}

// sendDismiss は端末群へ取り消しを送り、失敗して再試行が必要な端末を返す。
func (s Sender) sendDismiss(ctx context.Context, channelID string, regs []db.FCMToken) []db.FCMToken {
	if s.FCM == nil || len(regs) == 0 {
		return nil
	}
	tokens := make([]string, 0, len(regs))
	byToken := make(map[string]db.FCMToken, len(regs))
	for _, reg := range regs {
		tokens = append(tokens, reg.Token)
		byToken[reg.Token] = reg
	}
	s.debugf("dismiss fcm notifications for %d device(s)", len(tokens))
	data := map[string]string{
		"type":       "dismiss",
		"channel_id": channelID,
		"url":        "/?c=" + channelID,
	}
	var failed []db.FCMToken
	for _, res := range s.FCM.Send(ctx, tokens, fcm.Message{
		DataOnly:    true,
		Data:        data,
		CollapseKey: channelID,
	}) {
		if res.Unregistered {
			// DeleteFCMTokenByValue がその端末の管理行も消す。
			_ = db.DeleteFCMTokenByValue(s.DB, res.Token)
			log.Printf("pruned unregistered fcm token (status=%d)", res.Status)
			continue
		}
		if res.Err != nil {
			log.Printf("fcm dismiss error: %v", res.Err)
			if reg, ok := byToken[res.Token]; ok {
				failed = append(failed, reg)
			}
			continue
		}
		s.debugf("fcm dismissed status=%d", res.Status)
		if reg, ok := byToken[res.Token]; ok {
			if err := db.DeleteActiveNotificationForDeviceChannel(s.DB, reg.DeviceTokenID, channelID); err != nil {
				log.Printf("delete active notification: %v", err)
			}
		}
	}
	return failed
}
