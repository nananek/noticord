package config

import (
	"strings"
	"testing"

	"noticord/internal/auth"
)

func TestValidateAcceptsValidConfig(t *testing.T) {
	hash, err := auth.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOTICORD_ADMIN_USERNAME", "admin")
	t.Setenv("NOTICORD_ADMIN_PASSWORD_HASH", hash)
	t.Setenv("NOTICORD_ADMIN_PASSWORD", "")
	t.Setenv("NOTICORD_ORIGIN", "https://noticord.tailnet.ts.net/")
	cfg := LoadAdmin()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if !cfg.PasskeyAvailable() || cfg.Origin != "https://noticord.tailnet.ts.net" || cfg.RPID != "noticord.tailnet.ts.net" {
		t.Fatalf("unexpected passkey config: %+v", cfg)
	}
}

func TestValidateRejectsMissingOrInvalidConfig(t *testing.T) {
	hash, err := auth.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		user    string
		hash    string
		legacy  string
		wantSub string
	}{
		{"missing username", "", hash, "", "NOTICORD_ADMIN_USERNAME"},
		{"missing hash", "admin", "", "", "NOTICORD_ADMIN_PASSWORD_HASH"},
		{"broken hash", "admin", "$argon2id$v=19$m=1,t=3,p=2$x$y", "", "invalid"},
		{"legacy plaintext", "admin", hash, "old-password", "NOTICORD_ADMIN_PASSWORD"},
		{"control char username", "ad\nmin", hash, "", "NOTICORD_ADMIN_USERNAME"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NOTICORD_ADMIN_USERNAME", tc.user)
			t.Setenv("NOTICORD_ADMIN_PASSWORD_HASH", tc.hash)
			t.Setenv("NOTICORD_ADMIN_PASSWORD", tc.legacy)
			cfg := LoadAdmin()
			err := cfg.Validate()
			if err == nil {
				t.Fatal("Validate() succeeded; want error")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not mention %q", err, tc.wantSub)
			}
			if tc.name == "legacy plaintext" && !strings.Contains(err.Error(), "hash-password") {
				t.Fatalf("legacy error should explain migration: %q", err)
			}
		})
	}
}

func TestPasskeyDisabledWhenOriginUnsetOrInvalid(t *testing.T) {
	for _, origin := range []string{"", "http://noticord.example.com", "https://example.com/path", "not an origin", "https://example.com?x=1"} {
		t.Run(origin, func(t *testing.T) {
			t.Setenv("NOTICORD_ORIGIN", origin)
			cfg := LoadAdmin()
			if cfg.PasskeyAvailable() {
				t.Fatalf("passkey enabled for origin %q: %+v", origin, cfg)
			}
		})
	}
	// loopback の http は開発用に許可する。
	t.Setenv("NOTICORD_ORIGIN", "http://localhost:8080")
	cfg := LoadAdmin()
	if !cfg.PasskeyAvailable() || cfg.RPID != "localhost" {
		t.Fatalf("localhost origin: %+v", cfg)
	}
}

func TestRPIDOverride(t *testing.T) {
	t.Setenv("NOTICORD_ORIGIN", "https://noticord.tailnet.ts.net")
	t.Setenv("NOTICORD_RP_ID", "tailnet.ts.net")
	if cfg := LoadAdmin(); cfg.RPID != "tailnet.ts.net" {
		t.Fatalf("RPID = %q", cfg.RPID)
	}
	t.Setenv("NOTICORD_RP_ID", "evil.example.com")
	if cfg := LoadAdmin(); cfg.PasskeyAvailable() {
		t.Fatalf("unrelated RPID override enabled passkeys: %+v", cfg)
	}
}

func TestValidateRequiresCredentialsWhenFCMEnabled(t *testing.T) {
	hash, err := auth.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	a := Admin{Username: "admin", PasswordHash: hash, FCMEnabled: true}
	if err := a.Validate(); err == nil || !strings.Contains(err.Error(), "NOTICORD_FCM_CREDENTIALS_FILE") {
		t.Fatalf("enabled without credentials: err = %v", err)
	}
	a.FCMCredentials = "/run/secrets/fcm.json"
	if err := a.Validate(); err != nil {
		t.Fatalf("enabled with credentials: err = %v", err)
	}
	a = Admin{Username: "admin", PasswordHash: hash}
	if err := a.Validate(); err != nil {
		t.Fatalf("disabled without credentials: err = %v", err)
	}
}

func TestLoadAdminFCMEnv(t *testing.T) {
	t.Setenv("NOTICORD_FCM_ENABLED", "1")
	t.Setenv("NOTICORD_FCM_CREDENTIALS_FILE", "/run/secrets/fcm.json")
	t.Setenv("NOTICORD_FCM_PROJECT_ID", "my-project")
	a := LoadAdmin()
	if !a.FCMEnabled || a.FCMCredentials != "/run/secrets/fcm.json" || a.FCMProjectID != "my-project" {
		t.Fatalf("FCM env not loaded: %+v", a)
	}
	t.Setenv("NOTICORD_FCM_ENABLED", "")
	a = LoadAdmin()
	if a.FCMEnabled {
		t.Fatal("FCM must default to disabled")
	}
}
