package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"noticord/internal/auth"
)

// runHashPassword は `admin hash-password` の実装。
// TTY ではエコーなしで2回入力させ、非 TTY では標準入力から読む。
// 出力は .env にそのまま貼れる単一引用符付きの NOTICORD_ADMIN_PASSWORD_HASH= 行。
func runHashPassword(stdin *os.File, stdout, stderr io.Writer) int {
	if term.IsTerminal(int(stdin.Fd())) {
		fd := int(stdin.Fd())
		fmt.Fprint(stderr, "New admin password: ")
		p1, err := term.ReadPassword(fd)
		fmt.Fprintln(stderr)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		fmt.Fprint(stderr, "Confirm password: ")
		p2, err := term.ReadPassword(fd)
		fmt.Fprintln(stderr)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if string(p1) != string(p2) {
			fmt.Fprintln(stderr, "error: passwords do not match")
			return 2
		}
		return outputHash(string(p1), stdout, stderr)
	}

	raw, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
	if err != nil {
		fmt.Fprintf(stderr, "error: read stdin: %v\n", err)
		return 1
	}
	pw := string(raw)
	// 末尾の改行1つだけを除き、空白はそのまま残す。
	pw = strings.TrimSuffix(pw, "\n")
	pw = strings.TrimSuffix(pw, "\r")
	return outputHash(pw, stdout, stderr)
}

func outputHash(password string, stdout, stderr io.Writer) int {
	if password == "" {
		fmt.Fprintln(stderr, "error: password must not be empty")
		return 2
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		if errors.Is(err, os.ErrClosed) {
			fmt.Fprintln(stderr, "error: cannot read password")
		} else {
			fmt.Fprintf(stderr, "error: %v\n", err)
		}
		return 1
	}
	// PHC には $ が含まれる。docker compose の .env では単一引用符で囲み、
	// 変数展開で壊れないようにした形で出力する。
	fmt.Fprintf(stdout, "NOTICORD_ADMIN_PASSWORD_HASH='%s'\n", hash)
	return 0
}
