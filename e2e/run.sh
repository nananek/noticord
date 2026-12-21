#!/bin/sh
# discordgo E2E の実行スクリプト。
# 一時 DB で admin を起動し、Bot を作ってトークンを発行し、
# e2e-bot を実行して、後片付けまで行います。
set -eu
cd "$(dirname "$0")/.."

PORT="${E2E_PORT:-18099}"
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

OWNER_USER="e2e-owner"
OWNER_PASS="e2e-password"
HASH="$(printf '%s' "$OWNER_PASS" | "$WORK/admin" hash-password | sed -e "s/^NOTICORD_ADMIN_PASSWORD_HASH='//" -e "s/'$//")"

NOTICORD_INGEST_SOCKET="$WORK/ingest.sock" \
NOTICORD_DB="$WORK/e2e.db" \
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

curl -fsS -c "$WORK/cookies.txt" -H 'Content-Type: application/json' \
  -d "{\"username\":\"$OWNER_USER\",\"password\":\"$OWNER_PASS\"}" \
  "$BASE/api/login" > /dev/null

BOT_JSON="$(curl -fsS -b "$WORK/cookies.txt" -H 'Content-Type: application/json' \
  -d '{"name":"e2e-bot"}' "$BASE/api/bots")"
BOT_TOKEN="$(printf '%s' "$BOT_JSON" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')"
if [ -z "$BOT_TOKEN" ]; then echo "Bot トークンを取得できません: $BOT_JSON"; exit 1; fi

cd e2e
GOSUMDB=off go mod tidy
E2E_BASE_URL="$BASE" \
E2E_BOT_TOKEN="$BOT_TOKEN" \
E2E_OWNER_USER="$OWNER_USER" \
E2E_OWNER_PASSWORD="$OWNER_PASS" \
  go run . "$@"

