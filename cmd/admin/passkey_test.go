package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"

	"noticord/internal/config"
	"noticord/internal/db"
)

// softwareAuthenticator is a minimal ES256 authenticator used to exercise the
// real registration and login verification paths without a browser.
type softwareAuthenticator struct {
	key       *ecdsa.PrivateKey
	credID    []byte
	aaguid    [16]byte
	signCount uint32
}

func newSoftwareAuthenticator(t *testing.T) *softwareAuthenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	credID := make([]byte, 16)
	if _, err := rand.Read(credID); err != nil {
		t.Fatal(err)
	}
	var aaguid [16]byte
	if _, err := rand.Read(aaguid[:]); err != nil {
		t.Fatal(err)
	}
	return &softwareAuthenticator{key: key, credID: credID, aaguid: aaguid}
}

func (a *softwareAuthenticator) cosePublicKey(t *testing.T) []byte {
	t.Helper()
	x := make([]byte, 32)
	y := make([]byte, 32)
	a.key.PublicKey.X.FillBytes(x)
	a.key.PublicKey.Y.FillBytes(y)
	encoded, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{
			KeyType:   int64(webauthncose.EllipticKey),
			Algorithm: int64(webauthncose.AlgES256),
		},
		Curve:  int64(webauthncose.P256),
		XCoord: x,
		YCoord: y,
	})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func (a *softwareAuthenticator) authData(t *testing.T, rpID string, flags protocol.AuthenticatorFlags, includeCredential bool) []byte {
	t.Helper()
	rpHash := sha256.Sum256([]byte(rpID))
	buf := make([]byte, 0, 128)
	buf = append(buf, rpHash[:]...)
	buf = append(buf, byte(flags))
	buf = binary.BigEndian.AppendUint32(buf, a.signCount)
	if includeCredential {
		buf = append(buf, a.aaguid[:]...)
		buf = binary.BigEndian.AppendUint16(buf, uint16(len(a.credID)))
		buf = append(buf, a.credID...)
		buf = append(buf, a.cosePublicKey(t)...)
	}
	return buf
}

func b64url(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64urlJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b64url(b)
}

func mustMapField(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("field %q is not an object: %#v", key, m[key])
	}
	return v
}

func mustSliceField(t *testing.T, m map[string]any, key string) []any {
	t.Helper()
	v, ok := m[key].([]any)
	if !ok {
		t.Fatalf("field %q is not an array: %#v", key, m[key])
	}
	return v
}

func mustStringField(t *testing.T, m map[string]any, key string) string {
	t.Helper()
	v, ok := m[key].(string)
	if !ok || v == "" {
		t.Fatalf("field %q is not a non-empty string: %#v", key, m[key])
	}
	return v
}

func (a *softwareAuthenticator) registrationBody(t *testing.T, publicKey map[string]any, origin string) map[string]any {
	t.Helper()
	rp := mustMapField(t, publicKey, "rp")
	rpID := mustStringField(t, rp, "id")
	challenge := mustStringField(t, publicKey, "challenge")
	clientData := b64urlJSON(map[string]any{
		"type":      "webauthn.create",
		"challenge": challenge,
		"origin":    origin,
	})
	flags := protocol.FlagUserPresent | protocol.FlagUserVerified | protocol.FlagAttestedCredentialData
	authData := a.authData(t, rpID, flags, true)
	attestationObject, err := webauthncbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := b64url(a.credID)
	return map[string]any{
		"id":    id,
		"rawId": id,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    clientData,
			"attestationObject": b64url(attestationObject),
			"transports":        []string{"internal"},
		},
		"clientExtensionResults": map[string]any{},
	}
}

func (a *softwareAuthenticator) assertionBody(t *testing.T, publicKey map[string]any, origin string, userHandle []byte) map[string]any {
	t.Helper()
	rpID := mustStringField(t, publicKey, "rpId")
	challenge := mustStringField(t, publicKey, "challenge")
	clientDataJSON, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": challenge,
		"origin":    origin,
	})
	if err != nil {
		t.Fatal(err)
	}
	a.signCount++
	flags := protocol.FlagUserPresent | protocol.FlagUserVerified
	authData := a.authData(t, rpID, flags, false)
	clientDataHash := sha256.Sum256(clientDataJSON)
	digest := sha256.Sum256(append(append([]byte{}, authData...), clientDataHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	id := b64url(a.credID)
	return map[string]any{
		"id":    id,
		"rawId": id,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64url(clientDataJSON),
			"authenticatorData": b64url(authData),
			"signature":         b64url(sig),
			"userHandle":        b64url(userHandle),
		},
		"clientExtensionResults": map[string]any{},
	}
}

func registerOptionsFor(t *testing.T, mux http.Handler, cookie *http.Cookie, password, name string) (*http.Cookie, map[string]any) {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/register/options", map[string]string{
		"password": password, "name": name,
	}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("register options status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeJSONMap(t, rec)
	return recorderCookie(rec, ceremonyCookie), mustMapField(t, body, "publicKey")
}

func loginOptionsFor(t *testing.T, mux http.Handler) (*http.Cookie, map[string]any) {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/login/options", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("login options status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeJSONMap(t, rec)
	return recorderCookie(rec, ceremonyCookie), mustMapField(t, body, "publicKey")
}

func assertionWithCredentialID(t *testing.T, credID []byte) map[string]any {
	t.Helper()
	id := b64url(credID)
	clientDataJSON, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": "unknown",
		"origin":    "https://noticord.example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	authData := make([]byte, 37)
	return map[string]any{
		"id":    id,
		"rawId": id,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64url(clientDataJSON),
			"authenticatorData": b64url(authData),
			"signature":         b64url([]byte{1, 2, 3}),
			"userHandle":        b64url([]byte("user-handle")),
		},
		"clientExtensionResults": map[string]any{},
	}
}

func TestPasskeyRegisterOptionsShapeAndCeremonyCookie(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, d := newAdminMux(t, cfg)

	// Protected passkey endpoints require a session.
	if rec := doJSON(t, mux, http.MethodGet, "/api/passkeys", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated passkey list: %d", rec.Code)
	}
	if rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/register/options", map[string]string{
		"password": "correct horse battery staple", "name": "Laptop",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated register options: %d", rec.Code)
	}

	cookie := loginAsAdmin(t, mux)

	// A wrong password must not start a registration ceremony.
	wrong := doJSON(t, mux, http.MethodPost, "/api/passkeys/register/options", map[string]string{
		"password": "wrong", "name": "Laptop",
	}, cookie)
	if wrong.Code != http.StatusForbidden || !containsAny(wrong.Body.String(), "invalid_password") {
		t.Fatalf("wrong password options: %d %s", wrong.Code, wrong.Body.String())
	}

	// Seed one passkey so excludeCredentials has an entry to check.
	seeded := db.Passkey{
		ID: "pk-seeded", CredentialID: []byte{9, 8, 7, 6}, PublicKey: []byte{1, 2, 3},
		Transports: []string{"internal"}, Name: "Phone", CreatedAt: 100,
	}
	if err := db.InsertPasskey(d, seeded); err != nil {
		t.Fatal(err)
	}

	ceremony, publicKey := registerOptionsFor(t, mux, cookie, "correct horse battery staple", "Laptop")
	if ceremony == nil || ceremony.Value == "" {
		t.Fatal("register options did not set ceremony cookie")
	}
	if ceremony.Name != ceremonyCookie || !ceremony.HttpOnly || !ceremony.Secure || ceremony.Path != "/" || ceremony.SameSite != http.SameSiteLaxMode || ceremony.MaxAge <= 0 {
		t.Fatalf("unexpected ceremony cookie attributes: %+v", ceremony)
	}

	challenge := mustStringField(t, publicKey, "challenge")
	if raw, err := base64.RawURLEncoding.DecodeString(challenge); err != nil || len(raw) < 16 {
		t.Fatalf("challenge %q is not a base64url value of at least 16 bytes: %v", challenge, err)
	}
	rp := mustMapField(t, publicKey, "rp")
	if got := mustStringField(t, rp, "id"); got != cfg.RPID {
		t.Fatalf("rp.id = %q, want %q", got, cfg.RPID)
	}
	selection := mustMapField(t, publicKey, "authenticatorSelection")
	if got := mustStringField(t, selection, "residentKey"); got != "required" {
		t.Fatalf("residentKey = %q, want required", got)
	}
	if got, ok := selection["requireResidentKey"].(bool); !ok || !got {
		t.Fatalf("requireResidentKey = %#v, want true", selection["requireResidentKey"])
	}
	exclude := mustSliceField(t, publicKey, "excludeCredentials")
	if len(exclude) != 1 {
		t.Fatalf("excludeCredentials len = %d, want 1: %#v", len(exclude), exclude)
	}
	desc, ok := exclude[0].(map[string]any)
	if !ok {
		t.Fatalf("excludeCredentials[0] = %#v", exclude[0])
	}
	if got := mustStringField(t, desc, "id"); got != b64url(seeded.CredentialID) {
		t.Fatalf("excludeCredentials id = %q, want %q", got, b64url(seeded.CredentialID))
	}
	if got := mustStringField(t, desc, "type"); got != "public-key" {
		t.Fatalf("excludeCredentials type = %q", got)
	}
}

func TestPasskeyCeremonyExpiryReuseAndSessionBinding(t *testing.T) {
	cfg := testAdminConfig(t)
	s, mux, d := newAdminMux(t, cfg)
	now := time.Unix(1_700_000_000, 0)
	s.clock = func() time.Time { return now }

	sessionA := loginAsAdmin(t, mux)
	sessionB, _ := createTestSession(t, d)

	// A registration ceremony consumed by a different session must not register.
	ceremony, _ := registerOptionsFor(t, mux, sessionA, "correct horse battery staple", "Laptop")
	rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/register/verify", map[string]any{}, sessionB, ceremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "ceremony_invalid") {
		t.Fatalf("other session verify: %d %s", rec.Code, rec.Body.String())
	}
	// The ceremony was consumed even by the failed attempt.
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/register/verify", map[string]any{}, sessionA, ceremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "ceremony_invalid") {
		t.Fatalf("reuse after cross-session failure: %d %s", rec.Code, rec.Body.String())
	}

	// A ceremony is single-use: the first verify consumes it, the second is invalid.
	ceremony, _ = registerOptionsFor(t, mux, sessionA, "correct horse battery staple", "Laptop")
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/register/verify", map[string]any{}, sessionA, ceremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "registration_failed") {
		t.Fatalf("first verify with bad body: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/register/verify", map[string]any{}, sessionA, ceremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "ceremony_invalid") {
		t.Fatalf("second verify (reuse): %d %s", rec.Code, rec.Body.String())
	}

	// Expired ceremonies are rejected and removed.
	ceremony, _ = registerOptionsFor(t, mux, sessionA, "correct horse battery staple", "Laptop")
	now = now.Add(ceremonyTTL + time.Second)
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/register/verify", map[string]any{}, sessionA, ceremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "ceremony_invalid") {
		t.Fatalf("expired register ceremony: %d %s", rec.Code, rec.Body.String())
	}

	// Login ceremonies also expire and cannot be reused.
	loginCeremony, _ := loginOptionsFor(t, mux)
	now = now.Add(ceremonyTTL + time.Second)
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/login/verify", map[string]any{}, loginCeremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "ceremony_invalid") {
		t.Fatalf("expired login ceremony: %d %s", rec.Code, rec.Body.String())
	}

	loginCeremony, _ = loginOptionsFor(t, mux)
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/login/verify", map[string]any{}, loginCeremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "passkey_failed") {
		t.Fatalf("first login verify with bad body: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodPost, "/api/passkeys/login/verify", map[string]any{}, loginCeremony)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "ceremony_invalid") {
		t.Fatalf("reused login ceremony: %d %s", rec.Code, rec.Body.String())
	}

	var count int
	if err := d.QueryRow("SELECT COUNT(*) FROM webauthn_ceremonies").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("ceremony rows remain: %d", count)
	}
}

func TestPasskeyUnknownCredentialLoginReturns404(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, _ := newAdminMux(t, cfg)
	ceremony, _ := loginOptionsFor(t, mux)
	unknownID := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/login/verify",
		assertionWithCredentialID(t, unknownID), ceremony)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown credential status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeJSONMap(t, rec)
	if body["error"] != "unknown_credential" || body["rp_id"] != cfg.RPID || body["credential_id"] != b64url(unknownID) {
		t.Fatalf("unknown credential body = %#v", body)
	}
	if recorderCookie(rec, sessionCookie) != nil {
		t.Fatal("unknown credential unexpectedly created a session")
	}
}

func TestPasskeyListRenameDelete(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, d := newAdminMux(t, cfg)
	cookie := loginAsAdmin(t, mux)

	p1 := db.Passkey{
		ID: "pk-1", CredentialID: []byte{1, 2, 3}, PublicKey: []byte{7, 8, 9},
		Transports: []string{"internal", "hybrid"}, Name: "Laptop", CreatedAt: 1000, LastUsedAt: 2000,
	}
	p2 := db.Passkey{
		ID: "pk-2", CredentialID: []byte{4, 5, 6}, PublicKey: []byte{10, 11, 12},
		Name: "Phone", CreatedAt: 3000,
	}
	for _, p := range []db.Passkey{p1, p2} {
		if err := db.InsertPasskey(d, p); err != nil {
			t.Fatal(err)
		}
	}

	rec := doJSON(t, mux, http.MethodGet, "/api/passkeys", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeJSONMap(t, rec)
	if body["rpId"] != cfg.RPID || body["userHandle"] == "" {
		t.Fatalf("list body = %#v", body)
	}
	list, ok := body["passkeys"].([]any)
	if !ok || len(list) != 2 {
		t.Fatalf("passkeys = %#v", body["passkeys"])
	}
	first := list[0].(map[string]any)
	if first["id"] != "pk-1" || first["credential_id"] != b64url(p1.CredentialID) ||
		first["name"] != "Laptop" || int64(first["created_at"].(float64)) != 1000 ||
		int64(first["last_used_at"].(float64)) != 2000 {
		t.Fatalf("first passkey = %#v", first)
	}

	// Rename sends only the name; an empty name is rejected.
	rec = doJSON(t, mux, http.MethodPatch, "/api/passkeys/pk-1", map[string]string{"name": "  "}, cookie)
	if rec.Code != http.StatusBadRequest || !containsAny(rec.Body.String(), "name_required") {
		t.Fatalf("empty rename: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodPatch, "/api/passkeys/pk-1", map[string]string{"name": "Work laptop"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status=%d body=%s", rec.Code, rec.Body.String())
	}
	ps, err := db.ListPasskeys(d)
	if err != nil {
		t.Fatal(err)
	}
	if ps[0].Name != "Work laptop" {
		t.Fatalf("renamed passkey = %q", ps[0].Name)
	}

	// Delete requires the current password.
	rec = doJSON(t, mux, http.MethodDelete, "/api/passkeys/pk-1", map[string]string{"password": "wrong"}, cookie)
	if rec.Code != http.StatusForbidden || !containsAny(rec.Body.String(), "invalid_password") {
		t.Fatalf("delete wrong password: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodDelete, "/api/passkeys/pk-1", map[string]string{"password": ""}, cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("delete empty password: %d %s", rec.Code, rec.Body.String())
	}
	if got, err := db.GetPasskeyByID(d, "pk-1"); err != nil || got == nil {
		t.Fatalf("passkey deleted despite wrong password: %#v err=%v", got, err)
	}
	rec = doJSON(t, mux, http.MethodDelete, "/api/passkeys/pk-1", map[string]string{"password": "correct horse battery staple"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	ps, err = db.ListPasskeys(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].ID != "pk-2" {
		t.Fatalf("passkeys after delete = %#v", ps)
	}
}

func TestPasskeyUnavailableReturns503(t *testing.T) {
	cfg := config.Admin{Username: "admin", PasswordHash: testAdminHash(t), Lang: "en"}
	_, mux, d := newAdminMux(t, cfg)
	cookie := loginAsAdmin(t, mux)
	p := db.Passkey{ID: "pk", CredentialID: []byte{1}, PublicKey: []byte{2}, Name: "x", CreatedAt: 1}
	if err := db.InsertPasskey(d, p); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/passkeys", nil},
		{http.MethodPost, "/api/passkeys/register/options", map[string]string{"password": "correct horse battery staple", "name": "x"}},
		{http.MethodPatch, "/api/passkeys/pk", map[string]string{"name": "y"}},
		{http.MethodDelete, "/api/passkeys/pk", map[string]string{"password": "correct horse battery staple"}},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, tc.method, tc.path, tc.body, cookie)
		if rec.Code != http.StatusServiceUnavailable || !containsAny(rec.Body.String(), "passkey_unavailable") {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/login/options", map[string]any{})
	if rec.Code != http.StatusServiceUnavailable || !containsAny(rec.Body.String(), "passkey_unavailable") {
		t.Fatalf("login options unavailable: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPasskeyRegistrationAndLoginRoundTrip(t *testing.T) {
	cfg := testAdminConfig(t)
	_, mux, d := newAdminMux(t, cfg)
	cookie := loginAsAdmin(t, mux)
	auth := newSoftwareAuthenticator(t)

	ceremony, publicKey := registerOptionsFor(t, mux, cookie, "correct horse battery staple", "Laptop")
	regBody := auth.registrationBody(t, publicKey, cfg.Origin)
	rec := doJSON(t, mux, http.MethodPost, "/api/passkeys/register/verify", regBody, cookie, ceremony)
	if rec.Code != http.StatusOK {
		t.Fatalf("register verify: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeJSONMap(t, rec)
	pk := mustMapField(t, created, "passkey")
	if pk["name"] != "Laptop" || pk["credential_id"] != b64url(auth.credID) {
		t.Fatalf("created passkey = %#v", pk)
	}

	// The next registration options exclude the newly registered credential.
	excludeCeremony, opts := registerOptionsFor(t, mux, cookie, "correct horse battery staple", "Second")
	if excludeCeremony == nil {
		t.Fatal("second register options missing ceremony cookie")
	}
	exclude := mustSliceField(t, opts, "excludeCredentials")
	if len(exclude) != 1 {
		t.Fatalf("excludeCredentials after register = %#v", exclude)
	}
	desc := exclude[0].(map[string]any)
	if desc["id"] != b64url(auth.credID) {
		t.Fatalf("excludeCredentials id = %#v, want %s", desc["id"], b64url(auth.credID))
	}

	// List returns the RP ID and user handle the client needs for Signal API calls.
	listRec := doJSON(t, mux, http.MethodGet, "/api/passkeys", nil, cookie)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", listRec.Code, listRec.Body.String())
	}
	listBody := decodeJSONMap(t, listRec)
	userHandle, err := base64.RawURLEncoding.DecodeString(mustStringField(t, listBody, "userHandle"))
	if err != nil || len(userHandle) == 0 {
		t.Fatalf("userHandle = %#v err=%v", listBody["userHandle"], err)
	}
	if listBody["rpId"] != cfg.RPID {
		t.Fatalf("rpId = %#v", listBody["rpId"])
	}

	// Login with the registered credential.
	loginCeremony, loginOpts := loginOptionsFor(t, mux)
	if loginCeremony == nil {
		t.Fatal("login options missing ceremony cookie")
	}
	assertion := auth.assertionBody(t, loginOpts, cfg.Origin, userHandle)
	loginRec := doJSON(t, mux, http.MethodPost, "/api/passkeys/login/verify", assertion, loginCeremony)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login verify: %d %s", loginRec.Code, loginRec.Body.String())
	}
	session := recorderCookie(loginRec, sessionCookie)
	if session == nil || session.Value == "" {
		t.Fatal("passkey login did not set a session cookie")
	}
	me := doJSON(t, mux, http.MethodGet, "/api/me", nil, session)
	meBody := decodeJSONMap(t, me)
	if meBody["authed"] != true || meBody["username"] != "admin" {
		t.Fatalf("me after passkey login = %#v", meBody)
	}

	// Usage metadata and sign counter are updated.
	ps, err := db.ListPasskeys(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].SignCount != 1 || ps[0].LastUsedAt == 0 {
		t.Fatalf("passkey after login = %#v", ps)
	}
	var authMethod string
	if err := d.QueryRow("SELECT auth_method FROM sessions WHERE token_hash=?", hashToken(session.Value)).Scan(&authMethod); err != nil {
		t.Fatal(err)
	}
	if authMethod != "passkey" {
		t.Fatalf("auth_method = %q, want passkey", authMethod)
	}

	// A tampered assertion signature must not log in.
	loginCeremony, loginOpts = loginOptionsFor(t, mux)
	bad := auth.assertionBody(t, loginOpts, cfg.Origin, userHandle)
	resp := bad["response"].(map[string]any)
	rawSig, _ := base64.RawURLEncoding.DecodeString(resp["signature"].(string))
	rawSig[0] ^= 0xff
	resp["signature"] = b64url(rawSig)
	badRec := doJSON(t, mux, http.MethodPost, "/api/passkeys/login/verify", bad, loginCeremony)
	if badRec.Code != http.StatusUnauthorized || !containsAny(badRec.Body.String(), "passkey_failed") {
		t.Fatalf("tampered assertion: %d %s", badRec.Code, badRec.Body.String())
	}
	if recorderCookie(badRec, sessionCookie) != nil {
		t.Fatal("tampered assertion unexpectedly created a session")
	}
}
