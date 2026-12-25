package main

import (
	"log"
	"net/http"
	"strings"
	"unicode"

	"noticord/internal/db"
)

// FCM 登録トークンの最大長。実物のトークンは 200 バイト程度で、
// 上限は誤った巨大入力を弾くためのもの。
const fcmTokenMaxLen = 4096

// validFCMToken は FCM 登録トークンとして妥当な形か確認する。
// 空白と制御文字を含む値はトークンではあり得ない。
func validFCMToken(token string) bool {
	if token == "" || len(token) > fcmTokenMaxLen {
		return false
	}
	for _, r := range token {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// requireDevice はデバイストークン(Bearer)認証の端末を返す。
// FCM 登録は端末自身が行うものなので、セッション認証では受け付けない。
func (s *server) requireDevice(w http.ResponseWriter, r *http.Request) (*db.DeviceToken, bool) {
	ac, ok := authFromRequest(r)
	if !ok || ac.device == nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "device_token_required"})
		return nil, false
	}
	return ac.device, true
}

// registerFCMToken は POST /api/push/fcm/register。認証した端末の
// FCM トークンを登録・更新する。
func (s *server) registerFCMToken(w http.ResponseWriter, r *http.Request) {
	device, ok := s.requireDevice(w, r)
	if !ok {
		return
	}
	var body struct {
		Token    string `json:"token"`
		DataOnly bool   `json:"data_only"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	token := strings.TrimSpace(body.Token)
	if !validFCMToken(token) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_token"})
		return
	}
	if err := db.UpsertFCMTokenWithCapability(s.db, device.ID, token, body.DataOnly, s.now()); err != nil {
		log.Printf("register fcm token: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unregisterFCMToken は DELETE /api/push/fcm/register。認証した端末の
// FCM 登録を消す。本文に token があれば、その端末の登録と一致する場合だけ消す。
func (s *server) unregisterFCMToken(w http.ResponseWriter, r *http.Request) {
	device, ok := s.requireDevice(w, r)
	if !ok {
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	// 本文なしの DELETE も許す(その端末の登録をすべて消す)。
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
			return
		}
	}
	token := strings.TrimSpace(body.Token)
	if token != "" {
		regs, err := db.ListFCMTokens(s.db)
		if err != nil {
			log.Printf("list fcm tokens: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
			return
		}
		owned := false
		for _, reg := range regs {
			if reg.DeviceTokenID == device.ID && reg.Token == token {
				owned = true
			}
		}
		if !owned {
			// 他端末の登録や未登録の値は、無かったものとして扱う。
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if err := db.DeleteFCMTokenForDevice(s.db, device.ID); err != nil {
		log.Printf("unregister fcm token: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
