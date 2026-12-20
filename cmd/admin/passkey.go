package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"noticord/internal/db"
)

var (
	errPasskeyUnavailable = errors.New("passkeys are not configured")
	errCeremonyInvalid    = errors.New("ceremony invalid or expired")
)

type passkeyUser struct {
	handle      []byte
	name        string
	displayName string
	credentials []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u *passkeyUser) WebAuthnName() string                       { return u.name }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.displayName }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

type ceremonyPayload struct {
	Session     webauthn.SessionData `json:"session"`
	Name        string               `json:"name,omitempty"`
	SessionHash string               `json:"-"`
}

func (s *server) passkeyClient() (*webauthn.WebAuthn, error) {
	if !s.cfg.PasskeyAvailable() {
		return nil, errPasskeyUnavailable
	}
	s.waMu.Lock()
	defer s.waMu.Unlock()
	if s.wa != nil {
		return s.wa, nil
	}
	if s.waErr != nil {
		return nil, s.waErr
	}
	w, err := webauthn.New(&webauthn.Config{
		RPID:          s.cfg.RPID,
		RPDisplayName: "noticord",
		RPOrigins:     []string{s.cfg.Origin},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		},
		AttestationPreference: protocol.PreferNoAttestation,
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyTTL, TimeoutUVD: ceremonyTTL},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyTTL, TimeoutUVD: ceremonyTTL},
		},
	})
	if err != nil {
		s.waErr = err
		log.Printf("passkey config: %v", err)
		return nil, err
	}
	s.wa = w
	return w, nil
}

func (s *server) passkeyAvailable() bool {
	_, err := s.passkeyClient()
	return err == nil
}

func writePasskeyUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "passkey_unavailable"})
}

func (s *server) startCeremony(w http.ResponseWriter, kind, sessionHash, name string, session webauthn.SessionData) error {
	token := randToken()
	data, err := json.Marshal(ceremonyPayload{Session: session, Name: name})
	if err != nil {
		return err
	}
	now := s.now()
	// 期限切れの ceremony / session を掃除し、未認証の options 要求で
	// テーブルが際限なく増えないようにする。
	_, _ = db.DeleteExpiredCeremonies(s.db, now)
	_, _ = db.DeleteExpiredSessions(s.db, now)
	if err := db.CreateCeremony(s.db, db.Ceremony{
		TokenHash:   hashToken(token),
		Kind:        kind,
		SessionHash: sessionHash,
		Data:        string(data),
		CreatedAt:   now.Unix(),
		ExpiresAt:   now.Add(ceremonyTTL).Unix(),
	}); err != nil {
		return err
	}
	setCookie(w, ceremonyCookie, token, int(ceremonyTTL.Seconds()))
	return nil
}

func (s *server) takeCeremony(w http.ResponseWriter, r *http.Request, kind string) (*ceremonyPayload, error) {
	token := cookieValue(r, ceremonyCookie)
	if token == "" {
		return nil, errCeremonyInvalid
	}
	c, err := db.ConsumeCeremony(s.db, hashToken(token), s.now())
	clearCookie(w, ceremonyCookie)
	if err != nil {
		return nil, err
	}
	if c == nil || c.Kind != kind {
		return nil, errCeremonyInvalid
	}
	var payload ceremonyPayload
	if err := json.Unmarshal([]byte(c.Data), &payload); err != nil {
		return nil, errCeremonyInvalid
	}
	payload.SessionHash = c.SessionHash
	return &payload, nil
}

func transportsFromStrings(list []string) []protocol.AuthenticatorTransport {
	out := make([]protocol.AuthenticatorTransport, 0, len(list))
	for _, t := range list {
		switch protocol.AuthenticatorTransport(t) {
		case protocol.USB, protocol.NFC, protocol.BLE, protocol.SmartCard, protocol.Hybrid, protocol.Internal:
			out = append(out, protocol.AuthenticatorTransport(t))
		}
	}
	return out
}

func passkeyToWebauthn(p db.Passkey) webauthn.Credential {
	return webauthn.Credential{
		ID:        p.CredentialID,
		PublicKey: p.PublicKey,
		Transport: transportsFromStrings(p.Transports),
		Flags:     webauthn.NewCredentialFlags(protocol.AuthenticatorFlags(p.Flags)),
		Authenticator: webauthn.Authenticator{
			AAGUID:    p.AAGUID,
			SignCount: p.SignCount,
		},
	}
}

func credentialTransports(c *webauthn.Credential) []string {
	out := make([]string, 0, len(c.Transport))
	for _, t := range c.Transport {
		out = append(out, string(t))
	}
	return out
}

// drop empty name etc; preserve transport list for excludeCredentials.
func passkeyDescriptor(p db.Passkey) protocol.CredentialDescriptor {
	return protocol.CredentialDescriptor{
		Type:         protocol.PublicKeyCredentialType,
		CredentialID: protocol.URLEncodedBase64(p.CredentialID),
		Transport:    transportsFromStrings(p.Transports),
	}
}

type passkeyView struct {
	ID             string   `json:"id"`
	CredentialID   string   `json:"credential_id"`
	Name           string   `json:"name"`
	Transports     []string `json:"transports"`
	SignCount      uint32   `json:"sign_count"`
	BackupEligible bool     `json:"backup_eligible"`
	BackupState    bool     `json:"backup_state"`
	AAGUID         string   `json:"aaguid,omitempty"`
	CreatedAt      int64    `json:"created_at"`
	LastUsedAt     int64    `json:"last_used_at"`
}

func toPasskeyView(p db.Passkey) passkeyView {
	tr := p.Transports
	if tr == nil {
		tr = []string{}
	}
	v := passkeyView{
		ID:             p.ID,
		CredentialID:   base64.RawURLEncoding.EncodeToString(p.CredentialID),
		Name:           p.Name,
		Transports:     tr,
		SignCount:      p.SignCount,
		BackupEligible: p.BackupEligible,
		BackupState:    p.BackupState,
		CreatedAt:      p.CreatedAt,
		LastUsedAt:     p.LastUsedAt,
	}
	if len(p.AAGUID) > 0 {
		v.AAGUID = base64.RawURLEncoding.EncodeToString(p.AAGUID)
	}
	return v
}

func (s *server) passkeyRegisterOptions(w http.ResponseWriter, r *http.Request) {
	client, err := s.passkeyClient()
	if err != nil {
		writePasskeyUnavailable(w)
		return
	}
	ac, ok := authFromRequest(r)
	if !ok || (ac.session == nil && ac.device == nil) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	var body struct {
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	if !s.verifyPasswordLimited(w, body.Password) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if len([]rune(name)) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name_too_long"})
		return
	}
	handle, err := db.EnsurePasskeyUserHandle(s.db)
	if err != nil {
		log.Printf("passkey user handle: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	existing, err := db.ListPasskeys(s.db)
	if err != nil {
		log.Printf("list passkeys: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	exclude := make([]protocol.CredentialDescriptor, 0, len(existing))
	for _, p := range existing {
		exclude = append(exclude, passkeyDescriptor(p))
	}
	user := &passkeyUser{handle: handle, name: s.cfg.Username, displayName: s.cfg.Username}
	creation, session, err := client.BeginRegistration(user,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(exclude),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		log.Printf("passkey registration begin: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "passkey_error"})
		return
	}
	if err := s.startCeremony(w, "register", ac.sessionHash, name, *session); err != nil {
		log.Printf("passkey ceremony save: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"publicKey": creation.Response})
}

func (s *server) passkeyRegisterVerify(w http.ResponseWriter, r *http.Request) {
	client, err := s.passkeyClient()
	if err != nil {
		writePasskeyUnavailable(w)
		return
	}
	ac, ok := authFromRequest(r)
	if !ok || (ac.session == nil && ac.device == nil) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	payload, err := s.takeCeremony(w, r, "register")
	if err != nil || payload.SessionHash == "" || payload.SessionHash != ac.sessionHash {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ceremony_invalid"})
		return
	}
	body, err := readBody(w, r, maxPasskeyVerifyBody)
	if err != nil {
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body)
	if err != nil {
		log.Printf("passkey registration parse: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "registration_failed"})
		return
	}
	handle, err := db.EnsurePasskeyUserHandle(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	user := &passkeyUser{handle: handle, name: s.cfg.Username, displayName: s.cfg.Username}
	credential, err := client.CreateCredential(user, payload.Session, parsed)
	if err != nil {
		log.Printf("passkey registration verify: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "registration_failed"})
		return
	}
	if existing, err := db.GetPasskeyByCredentialID(s.db, credential.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	} else if existing != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "credential_exists"})
		return
	}
	name := strings.TrimSpace(payload.Name)
	if name == "" {
		name = "Passkey"
	}
	p := db.Passkey{
		ID:             randToken(),
		CredentialID:   credential.ID,
		PublicKey:      credential.PublicKey,
		Transports:     credentialTransports(credential),
		SignCount:      credential.Authenticator.SignCount,
		Flags:          uint32(credential.Flags.ProtocolValue()),
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
		AAGUID:         credential.Authenticator.AAGUID,
		Name:           name,
		CreatedAt:      s.now().Unix(),
		LastUsedAt:     0,
	}
	if err := db.InsertPasskey(s.db, p); err != nil {
		log.Printf("passkey insert: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "passkey": toPasskeyView(p)})
}

func (s *server) passkeyLoginOptions(w http.ResponseWriter, r *http.Request) {
	client, err := s.passkeyClient()
	if err != nil {
		writePasskeyUnavailable(w)
		return
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxSmallBody)
	}
	assertion, session, err := client.BeginDiscoverableLogin()
	if err != nil {
		log.Printf("passkey login begin: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "passkey_error"})
		return
	}
	if err := s.startCeremony(w, "login", "", "", *session); err != nil {
		log.Printf("passkey ceremony save: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"publicKey": assertion.Response})
}

func (s *server) passkeyLoginVerify(w http.ResponseWriter, r *http.Request) {
	client, err := s.passkeyClient()
	if err != nil {
		writePasskeyUnavailable(w)
		return
	}
	limiter := s.getLimiter()
	if retry, ok := limiter.allow(); !ok {
		writeRateLimited(w, retry)
		return
	}
	payload, err := s.takeCeremony(w, r, "login")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ceremony_invalid"})
		return
	}
	body, err := readBody(w, r, maxPasskeyVerifyBody)
	if err != nil {
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		limiter.fail()
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_failed"})
		return
	}
	credID := base64.RawURLEncoding.EncodeToString(parsed.RawID)
	stored, err := db.GetPasskeyByCredentialID(s.db, parsed.RawID)
	if err != nil {
		limiter.fail()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if stored == nil {
		limiter.fail()
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":         "unknown_credential",
			"rp_id":         s.cfg.RPID,
			"credential_id": credID,
		})
		return
	}
	handle, err := db.EnsurePasskeyUserHandle(s.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		if !bytes.Equal(userHandle, handle) {
			return nil, errors.New("user handle mismatch")
		}
		p, err := db.GetPasskeyByCredentialID(s.db, rawID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, errors.New("unknown credential")
		}
		return &passkeyUser{
			handle:      handle,
			name:        s.cfg.Username,
			displayName: s.cfg.Username,
			credentials: []webauthn.Credential{passkeyToWebauthn(*p)},
		}, nil
	}
	verified, err := client.ValidateDiscoverableLogin(handler, payload.Session, parsed)
	if err != nil {
		limiter.fail()
		var unknown *protocol.ErrorUnknownCredential
		if errors.As(err, &unknown) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error":         "unknown_credential",
				"rp_id":         s.cfg.RPID,
				"credential_id": credID,
			})
			return
		}
		log.Printf("passkey login verify: %v", err)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "passkey_failed"})
		return
	}
	if err := db.UpdatePasskeyUsage(s.db, stored.ID, verified.Authenticator.SignCount,
		uint32(verified.Flags.ProtocolValue()), verified.Flags.BackupEligible, verified.Flags.BackupState, s.now().Unix()); err != nil {
		log.Printf("passkey usage update: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	limiter.reset()
	if err := s.newSession(w, "passkey"); err != nil {
		log.Printf("create session: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) listPasskeys(w http.ResponseWriter, r *http.Request) {
	if !s.passkeyAvailable() {
		writePasskeyUnavailable(w)
		return
	}
	handle, err := db.EnsurePasskeyUserHandle(s.db)
	if err != nil {
		log.Printf("passkey user handle: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	ps, err := db.ListPasskeys(s.db)
	if err != nil {
		log.Printf("list passkeys: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	views := make([]passkeyView, 0, len(ps))
	for _, p := range ps {
		views = append(views, toPasskeyView(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rpId":       s.cfg.RPID,
		"userHandle": base64.RawURLEncoding.EncodeToString(handle),
		"passkeys":   views,
	})
}

func (s *server) renamePasskey(w http.ResponseWriter, r *http.Request) {
	if !s.passkeyAvailable() {
		writePasskeyUnavailable(w)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name_required"})
		return
	}
	if len([]rune(name)) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name_too_long"})
		return
	}
	id := r.PathValue("id")
	p, err := db.GetPasskeyByID(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if p == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	if err := db.RenamePasskey(s.db, id, name); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	p.Name = name
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "passkey": toPasskeyView(*p)})
}

func (s *server) deletePasskey(w http.ResponseWriter, r *http.Request) {
	if !s.passkeyAvailable() {
		writePasskeyUnavailable(w)
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body, maxSmallBody); err != nil {
		return
	}
	if !s.verifyPasswordLimited(w, body.Password) {
		return
	}
	id := r.PathValue("id")
	p, err := db.GetPasskeyByID(s.db, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	if p == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	if err := db.DeletePasskey(s.db, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
