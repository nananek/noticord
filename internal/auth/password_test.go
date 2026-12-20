package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	ok, err := VerifyPassword("correct horse battery staple", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword(correct) = %v, %v", ok, err)
	}
	ok, err = VerifyPassword("wrong password", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword(wrong) = %v, %v", ok, err)
	}
	// 同じパスワードでもソルトが違えばハッシュは異なる。
	hash2, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if hash == hash2 {
		t.Fatal("two hashes for the same password should differ by salt")
	}
}

func TestVerifyPasswordRejectsBrokenHashes(t *testing.T) {
	for name, hash := range map[string]string{
		"empty":         "",
		"not phc":       "plain-password",
		"bcrypt":        "$2a$10$abcdefghijklmnopqrstuuuuuuuuuuuuuuuuuuuuuuuuuuu",
		"bad algorithm": "$argon2i$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"bad version":   "$argon2id$v=16$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"missing p":     "$argon2id$v=19$m=65536,t=3$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"duplicate m":   "$argon2id$v=19$m=65536,m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"bad base64":    "$argon2id$v=19$m=65536,t=3,p=2$!!!!$AAAA",
		"short salt":    "$argon2id$v=19$m=65536,t=3,p=2$AAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"short key":     "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAA",
		"huge memory":   "$argon2id$v=19$m=4294967295,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"huge time":     "$argon2id$v=19$m=65536,t=999,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"huge threads":  "$argon2id$v=19$m=65536,t=3,p=255$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"zero memory":   "$argon2id$v=19$m=0,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	} {
		t.Run(name, func(t *testing.T) {
			ok, err := VerifyPassword("x", hash)
			if err == nil || ok {
				t.Fatalf("VerifyPassword(%q) = %v, %v; want error", hash, ok, err)
			}
			if _, err := ParseHash(hash); err == nil {
				t.Fatalf("ParseHash(%q) succeeded; want error", hash)
			}
		})
	}
}

func TestDummyHashIsValidAndNeverMatches(t *testing.T) {
	if _, err := ParseHash(DummyHash); err != nil {
		t.Fatalf("DummyHash must be a valid PHC string: %v", err)
	}
	for _, pw := range []string{"", "password", "noticord"} {
		ok, err := VerifyPassword(pw, DummyHash)
		if err != nil || ok {
			t.Fatalf("VerifyPassword(%q, DummyHash) = %v, %v", pw, ok, err)
		}
	}
}
