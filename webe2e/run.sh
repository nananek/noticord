#!/bin/sh
# Web UI 描画スモークテストの実行スクリプト。
# 一時 DB で admin を起動し、ヘッドレス Chrome で開いて
# ログイン画面が描画されることと、未捕捉例外がないことを確かめます。
set -eu
cd "$(dirname "$0")/.."

PORT="${WEBE2E_PORT:-18098}"
BASE="http://127.0.0.1:${PORT}"
WORK="$(mktemp -d)"
ADMIN_PID=""
cleanup() {
  if [ -n "$ADMIN_PID" ]; then kill "$ADMIN_PID" 2>/dev/null || true; fi
  rm -rf "$WORK"
}
trap cleanup EXIT

export GOFLAGS="${GOFLAGS:-} -mod=mod"
export GOSUMDB="${GOSUMDB:-off}"

go build -o "$WORK/admin" ./cmd/admin

OWNER_USER="webe2e-owner"
OWNER_PASS="webe2e-password"
HASH="$(printf '%s' "$OWNER_PASS" | "$WORK/admin" hash-password | sed -e "s/^NOTICORD_ADMIN_PASSWORD_HASH='//" -e "s/'$//")"

NOTICORD_INGEST_SOCKET="$WORK/ingest.sock" \
NOTICORD_DB="$WORK/webe2e.db" \
NOTICORD_LISTEN="127.0.0.1:${PORT}" \
NOTICORD_ADMIN_USERNAME="$OWNER_USER" \
NOTICORD_ADMIN_PASSWORD_HASH="$HASH" \
  "$WORK/admin" > "$WORK/admin.log" 2>&1 &
ADMIN_PID=$!

i=0
until curl -fsS "$BASE/" > /dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -gt 50 ]; then echo "admin が起動しません"; cat "$WORK/admin.log"; exit 1; fi
  sleep 0.2
done

cd webe2e
GOSUMDB=off go mod tidy
WEBE2E_BASE_URL="$BASE" go run .
