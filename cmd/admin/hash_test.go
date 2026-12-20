package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"noticord/internal/auth"
)

func TestHashPasswordCommandNonTTY(t *testing.T) {
	dir := t.TempDir()
	inPath := dir + "/stdin"
	// 末尾の空白は保持し、末尾改行1つだけを除く。
	if err := os.WriteFile(inPath, []byte("pass word \r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(inPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out, errOut bytes.Buffer
	code := runHashPassword(f, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit code = %d stderr=%s", code, errOut.String())
	}
	line := strings.TrimSuffix(out.String(), "\n")
	if !strings.HasPrefix(line, "NOTICORD_ADMIN_PASSWORD_HASH='$argon2id$") || !strings.HasSuffix(line, "'") {
		t.Fatalf("output line = %q", line)
	}
	hash := strings.TrimSuffix(strings.TrimPrefix(line, "NOTICORD_ADMIN_PASSWORD_HASH='"), "'")
	ok, err := auth.VerifyPassword("pass word ", hash)
	if err != nil || !ok {
		t.Fatalf("printed hash did not verify: ok=%v err=%v", ok, err)
	}
	if strings.Contains(out.String(), "pass word") {
		t.Fatal("plaintext password leaked to stdout")
	}
	if strings.Contains(errOut.String(), "pass word") {
		t.Fatal("plaintext password leaked to stderr")
	}
}

func TestHashPasswordCommandRejectsEmpty(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "empty")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out, errOut bytes.Buffer
	if code := runHashPassword(f, &out, &errOut); code == 0 {
		t.Fatal("empty password accepted")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q", out.String())
	}
}
