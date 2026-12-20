// Package auth は管理画面のパスワードハッシュ(Argon2id PHC)を扱う。
// ハッシュ形式は PHC 文字列 "$argon2id$v=19$m=...,t=...,p=...$salt$hash"。
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	// DefaultParams は生成時の Argon2id パラメータ(64 MiB, t=3, p=2)。
	defaultMemory  uint32 = 64 * 1024 // KiB
	defaultTime    uint32 = 3
	defaultThreads uint8  = 2
	saltLength            = 16
	keyLength             = 32

	// 検証時に受け付ける上限。異常に大きいパラメータで計算資源を
	// 枯渇させないための境界で、通常の生成値(64 MiB)は十分内側。
	maxMemory  uint32 = 256 * 1024 // KiB (256 MiB)
	maxTime    uint32 = 10
	maxThreads uint8  = 8
	minMemory  uint32 = 1024 // KiB
	minSaltLen        = 8
	maxSaltLen        = 64
	minKeyLen         = 16
	maxKeyLen         = 64
)

// DummyHash はユーザー名不一致時にも同じコストの Argon2id を回すための固定ハッシュ。
// 対応する平文は存在しない(常に検証失敗になる)。
const DummyHash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// ErrInvalidHash は PHC 文字列が壊れているか、許可しないパラメータであることを表す。
var ErrInvalidHash = errors.New("invalid argon2id hash")

// Params は PHC から読み取った Argon2id のパラメータ。
type Params struct {
	Memory  uint32
	Time    uint32
	Threads uint8
	Salt    []byte
	Hash    []byte
}

// HashPassword は平文パスワードから Argon2id PHC 文字列を生成する。
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, defaultTime, defaultMemory, defaultThreads, keyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		defaultMemory, defaultTime, defaultThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// ParseHash は PHC 文字列を検証し、パラメータとソルト・ハッシュを取り出す。
func ParseHash(encoded string) (Params, error) {
	var p Params
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return p, fmt.Errorf("%w: expected $argon2id$v=19$...", ErrInvalidHash)
	}
	var m, t uint32
	var threads uint8
	var seenM, seenT, seenP bool
	for _, item := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(item, "=")
		if !ok || v == "" {
			return p, fmt.Errorf("%w: bad parameter", ErrInvalidHash)
		}
		switch k {
		case "m":
			if seenM {
				return p, fmt.Errorf("%w: duplicate m", ErrInvalidHash)
			}
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil {
				return p, fmt.Errorf("%w: bad m", ErrInvalidHash)
			}
			m, seenM = uint32(n), true
		case "t":
			if seenT {
				return p, fmt.Errorf("%w: duplicate t", ErrInvalidHash)
			}
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil {
				return p, fmt.Errorf("%w: bad t", ErrInvalidHash)
			}
			t, seenT = uint32(n), true
		case "p":
			if seenP {
				return p, fmt.Errorf("%w: duplicate p", ErrInvalidHash)
			}
			n, err := strconv.ParseUint(v, 10, 8)
			if err != nil {
				return p, fmt.Errorf("%w: bad p", ErrInvalidHash)
			}
			threads, seenP = uint8(n), true
		default:
			return p, fmt.Errorf("%w: unknown parameter %q", ErrInvalidHash, k)
		}
	}
	if !seenM || !seenT || !seenP {
		return p, fmt.Errorf("%w: missing parameter", ErrInvalidHash)
	}
	if m < minMemory || m > maxMemory || t < 1 || t > maxTime || threads < 1 || threads > maxThreads {
		return p, fmt.Errorf("%w: parameters out of range", ErrInvalidHash)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < minSaltLen || len(salt) > maxSaltLen {
		return p, fmt.Errorf("%w: bad salt", ErrInvalidHash)
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) < minKeyLen || len(key) > maxKeyLen {
		return p, fmt.Errorf("%w: bad key", ErrInvalidHash)
	}
	p = Params{Memory: m, Time: t, Threads: threads, Salt: salt, Hash: key}
	return p, nil
}

// VerifyPassword は平文が PHC ハッシュと一致するかを定数時間比較で確かめる。
func VerifyPassword(password, encoded string) (bool, error) {
	p, err := ParseHash(encoded)
	if err != nil {
		return false, err
	}
	derived := argon2.IDKey([]byte(password), p.Salt, p.Time, p.Memory, p.Threads, uint32(len(p.Hash)))
	return subtle.ConstantTimeCompare(derived, p.Hash) == 1, nil
}
