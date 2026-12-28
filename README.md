**English** | [日本語](README.ja.md)

# noticord

A lightweight, single-user app that issues **Discord-compatible Webhook URLs** and delivers incoming
notifications to a **PWA via Web Push**. Just paste a noticord URL into the "Discord Webhook" target of any
service (Grafana / Uptime Kuma / GitHub / Alertmanager, etc.) and OS notifications land on your phone/PC.
Embeds are rendered Discord-style in the history view.

## Android client (F-Droid)

The Android app is distributed from a self-hosted F-Droid repository.
It shows unread and awaiting counts in the channel list, lets you toggle notification sound in
Settings (on by default), dismisses a channel's notifications when opened
(`POST /api/channels/{id}/dismiss`), and marks messages read individually
(`POST /api/messages/{id}/read`). Long-pressing a message opens a menu to mark it read, mark it unread
(`POST /api/messages/{id}/unread`), or delete it (`DELETE /api/messages/{id}`); long-pressing a channel
offers bulk deletion of read, non-awaiting messages (`POST /api/channels/{id}/archive`).
`POST /api/channels/{id}/read` marks a whole channel read and dismisses its notifications. On wide
screens, a splitter between the list and detail panes can be dragged and double-tapped to reset.
FCM messages are data-only so the app can display and cancel them locally.
See [`client/README.md`](client/README.md).

```
https://nananek.github.io/noticord/fdroid/repo
```

![F-Droid repository registration QR](docs/fdroid-repo-qr.png)

In the F-Droid "Repositories" screen, scan the QR code or add the URL above.
See [`fdroid/README.md`](fdroid/README.md) for detailed steps.

## Architecture (2 Tailscale nodes / 3 services)

```
                     tailnet (HTTPS, MagicDNS)
                       │                      │
        noticord node ─┘                      └─ noticord-webhook node
   ┌──────────────────────────┐        ┌──────────────────────────────┐
   │ tailscale ──netns── admin│        │ tailscale-webhook            │
   │  PWA / admin API (TCP)   │        │  Discord-compatible URL      │
   │  ingest (UDS)            │        │  → unix:/run/noticord/ingest.sock
   └────────────┬─────────────┘        └──────────────┬───────────────┘
                │   admin owns DB / VAPID / Web Push  │
                └── /run/noticord/ingest.sock ────────┘
```

- **Two Tailscale nodes.** `noticord` exposes the admin screen (PWA / admin API) and `noticord-webhook`
  exposes only the Discord-compatible Webhook ingress. The Webhook endpoint is not published to the public
  internet; only devices allowed by the tailnet ACL can reach each node.
- **No bridge network between containers.** The only contact point between admin and tailscale-webhook is
  **a single UDS** (`/run/noticord/ingest.sock`).
- The admin UDS server only exposes the ingest route (`/api/webhooks/*`), so even if the Webhook node were
  compromised it could **only post notifications** — it cannot reach the admin API, history, or subscriptions.
- Web Push sending is done by admin (which has egress); the Webhook node only talks to Tailscale and the UDS.
- The custom container (admin) is built on `gcr.io/distroless/static:nonroot`: **~9.5MB binary (~20MB image) / no cgo / non-root (uid 65532)**.

| Service | Image | Role |
|---|---|---|
| tailscale | `tailscale/tailscale` | Expose admin over HTTPS on the tailnet (node `noticord`, serve) |
| admin | distroless/static:nonroot (custom) | PWA / admin API / ingest / DB / Push |
| tailscale-webhook | `tailscale/tailscale` | Webhook ingress only on the tailnet (node `noticord-webhook`), proxying to the ingest UDS |

## Requirements

- Docker / Docker Compose
- A Tailscale account with **two nodes** (admin screen and Webhook ingress)

## Setup

### 1. Prepare the data/socket directories

Make the bind-mounted directories writable by the container's run user (distroless nonroot = **uid 65532**).

```bash
mkdir -p data run
sudo chown -R 65532:65532 data run
```

### 2. Tailscale auth keys

Issue **two** Auth keys at [Tailscale admin > Settings > Keys](https://login.tailscale.com/admin/settings/keys)
(Reusable / Ephemeral recommended):

- `TS_AUTHKEY` for the admin screen node (`noticord`)
- `TS_AUTHKEY_WEBHOOK` for the Webhook node (`noticord-webhook`)

Enable **HTTPS / MagicDNS** on your tailnet (serve uses the `${TS_CERT_DOMAIN}` certificate).
If you use a tagged Auth key, specify the tag when creating the key (e.g. `tag:noticord-webhook`);
the tag determines which ACL rules apply to that node.

### 3. Tailnet ACL (separate admin and Webhook access)

Split access by node so that only your devices can reach the admin screen and only sender devices
can reach the Webhook node. Default-deny means everything else is blocked. Example policy:

```json
{
  "tagOwners": {
    "tag:noticord-sender": ["autogroup:admin"]
  },
  "acls": [
    // Admin screen (noticord): only your own devices
    { "action": "accept", "src": ["you@example.com"], "dst": ["noticord:443"] },
    // Webhook node (noticord-webhook): only devices carrying the sender tag
    { "action": "accept", "src": ["tag:noticord-sender"], "dst": ["noticord-webhook:443"] }
  ]
}
```

Adjust users/tags to your tailnet. Devices that send Webhooks must also be on the tailnet; external SaaS
services cannot post to `noticord-webhook`.

### 4. .env

```bash
cp .env.example .env
$EDITOR .env
```

| Variable | Description |
|---|---|
| `TS_AUTHKEY` | Tailscale auth key for the admin screen node (`noticord`) |
| `TS_AUTHKEY_WEBHOOK` | Tailscale auth key for the Webhook node (`noticord-webhook`) |
| `NOTICORD_PUBLIC_URL` | Base URL of the Webhook node (e.g. `https://noticord-webhook.<your-tailnet>.ts.net`). Used to display the Webhook URL in the admin screen |
| `NOTICORD_ADMIN_USERNAME` | Admin login username (required) |
| `NOTICORD_ADMIN_PASSWORD_HASH` | Argon2id PHC hash of the admin password (required). Wrap it in single quotes |
| `NOTICORD_ORIGIN` | HTTPS origin of the admin screen node for passkeys (e.g. `https://noticord.<your-tailnet>.ts.net`). Passkeys stay disabled when unset or invalid |
| `NOTICORD_RP_ID` | Optional WebAuthn RP ID override. Defaults to the host name of `NOTICORD_ORIGIN` |
| `NOTICORD_VAPID_SUBJECT` | VAPID contact (`mailto:you@example.com`) |
| `NOTICORD_FCM_ENABLED` | Set to `1` to also send notifications to the Android app through Firebase Cloud Messaging. Disabled when unset |
| `NOTICORD_FCM_CREDENTIALS_FILE` | Path to the Firebase service account JSON inside the container (required when FCM is enabled). Mount the file; never paste its contents into the environment |
| `NOTICORD_FCM_PROJECT_ID` | Optional Firebase project override. Defaults to the `project_id` in the service account JSON |
| `NOTICORD_LANG` | UI language. `en` or `ja` (unset or unknown → `en`). Passed through to the admin container |

#### Generate the password hash

Plaintext passwords and unauthenticated mode are no longer supported. Generate an Argon2id PHC hash with either command and paste the printed line into `.env`:

```bash
docker compose run --rm admin hash-password
# or
go run ./cmd/admin hash-password
```

The output is a single line of the form `NOTICORD_ADMIN_PASSWORD_HASH='$argon2id$...'`. Keep the single quotes: the `$` characters would otherwise be expanded by Compose.

#### Migrating from `NOTICORD_ADMIN_PASSWORD`

The old plaintext `NOTICORD_ADMIN_PASSWORD` and the no-auth mode are removed. If the old variable is still set, admin refuses to start and exits with a migration message.

1. Set `NOTICORD_ADMIN_USERNAME` and `NOTICORD_ADMIN_PASSWORD_HASH` in `.env`.
2. Delete `NOTICORD_ADMIN_PASSWORD` from `.env`.
3. To use passkeys, set `NOTICORD_ORIGIN` as well.
4. Restart with `docker compose up -d --build`.

#### Migrating from the cloudflared setup

1. Issue a second Tailscale auth key and add `TS_AUTHKEY_WEBHOOK` to `.env`.
2. Change `NOTICORD_PUBLIC_URL` to the new Webhook node URL (`https://noticord-webhook.<your-tailnet>.ts.net`).
3. If you no longer use cloudflared, remove `TUNNEL_TOKEN` from `.env`. To keep it running alongside, leave it in place and add `--profile cloudflared` when starting in step 4.
4. Update the Webhook target URL configured in sending services to the new host, then restart with
   `docker compose up -d --build`. Existing tokens stay valid.

#### Running cloudflared alongside (optional)

By default, Webhooks are only accepted from inside the tailnet. If you also want to accept them on a public URL, cloudflared can run alongside. Set `TUNNEL_TOKEN` in `.env`, configure the Public Hostname in the Zero Trust dashboard with Type "Unix Socket" and URL `/run/noticord/ingest.sock`, then start with:

```bash
docker compose --profile cloudflared up -d --build
```

cloudflared only starts when the profile is enabled. Requests from the tailnet and from the public URL reach the same ingest UDS. The admin screen is not exposed publicly.

#### Register a passkey

1. Sign in to the admin screen with your username and password.
2. Open **Settings** at the bottom of the sidebar and select the **Security** tab.
3. Enter your current password and an optional name, then choose **Add passkey**.
4. Follow the browser prompt to create the passkey.

After registration you can sign in from **Sign in with a passkey** or from the username field's autofill. You can rename a passkey in the Security tab of Settings; deleting one requires your current password. When `NOTICORD_ORIGIN` is not configured, the Security tab explains that passkeys need configuration and disables adding one.

### 5. Start

```bash
docker compose up -d --build
```

- Admin screen: `https://noticord.<your-tailnet>.ts.net/` on the tailnet (find the MagicDNS name with `tailscale status`)
- Webhook URL: `https://noticord-webhook.<your-tailnet>.ts.net/api/webhooks/<id>/<token>` (issue one via "Webhook URL" in the admin screen → copy it into each service). Sending services must also be on the tailnet; external SaaS services cannot send to the Webhook node.

## Usage

1. Open the admin screen over the tailnet, sign in with your username and password (or a passkey), and
   **Add to Home Screen** to install the PWA.
2. Open **Settings** at the bottom of the sidebar, select the **Notifications** tab, and tap **"Enable notifications"** → grant permission.
   Enable it on multiple devices to receive on all of them. The same tab also lets you send a test
   notification and toggle the notification sound on/off.
3. Create a Discord-compatible URL with "Issue URL" and paste it into the Discord Webhook target of the sending service.
4. Incoming notifications appear as OS notifications and in the mailbox-style history. The list is
   ordered **awaiting → unread → other** (newest first within each group); opening a row shows the body
   and marks that message read. Wide screens show the list above the body, while narrow screens switch
   between the list and the message view. Awaiting applies to bot posts with interactive components and
   clears when the bot edits the message. Opening a channel dismisses its notifications on registered
   devices (including FCM notifications on Android). Embeds (title / description / fields / image /
   footer / color / basic Markdown) are rendered.
   - Right-click or long-press a list row for **Mark as read**, **Mark as unread**, and **Delete**
     (ContextMenu or Shift+F10 also opens the menu; Esc or an outside click closes it). Delete asks for
     confirmation, and deleting the selected message selects a neighbor instead.
   - The channel menu's **Delete read messages** permanently removes only read, non-awaiting messages in
     that channel (`POST /api/channels/{id}/archive`, attachments included; irreversible). Open clients
     receive a bulk delete over SSE and show only the remaining unread/awaiting messages.
   - At widths of 760px and above, drag the splitter between the list and detail panes to resize them.
     Double-click resets to the default half, arrow keys adjust it, and the height is saved in the browser.
5. Manage passkeys, linked devices, and bots, and log out from the tabs in Settings. Create multiple named bots in the **Bots** tab; each can be renamed, have its token reissued, or be deleted. A token plaintext is shown only once when created or reissued.

### Discord compatibility

`POST /api/webhooks/{id}/{token}` accepts:

- `application/json` (`content`, `username`, `avatar_url`, `embeds[]`)
- `payload_json` in `application/x-www-form-urlencoded` / `multipart/form-data`
- Images in multipart `files[n]` (`image/jpeg`, `image/png`, `image/gif`, or `image/webp`; 10 MiB for the complete request)
- `?wait=true` (returns the message object; default is `204 No Content`)

Embeds preserve `title / description / url / color / author / fields[] / image / thumbnail / footer / timestamp`.
OS notifications are plain text so they are summarized, while the history view shows full decoration
(basic Markdown: `**bold**` `*italic*` `__underline__` `~~strikethrough~~` `` `code` `` `[text](url)`).

Quick test (from a device on the tailnet that is allowed to reach the Webhook node):

```bash
curl -X POST "$NOTICORD_PUBLIC_URL/api/webhooks/<id>/<token>" \
  -H 'Content-Type: application/json' \
  -d '{"username":"test","embeds":[{"title":"hello","description":"**bold** and `code`","color":5814783}]}'
```

An image-only message is valid. Use `payload_json` and a uniquely numbered `files[n]` field (where `n` is
an integer from 0 through 2147483647); the optional `attachments` array adds its description. This bounded
index range is separate from the snowflake-shaped IDs returned for stored attachments, so PATCH can retain an
existing image while adding any valid `files[n]`. Images are stored in the SQLite history and displayed only
after logging in to the private admin screen (the Webhook endpoint never serves image bytes).

```bash
curl -X POST "$WEBHOOK_URL?wait=true" \
  -F 'payload_json={"embeds":[{"image":{"url":"attachment://graph.png"}}],"attachments":[{"id":0,"filename":"graph.png","description":"Daily graph"}]}' \
  -F 'files[0]=@graph.png;type=image/png'
```

### Bot message components (buttons and string select)

Messages posted through the Discord-compatible Bot API (`/api/v10/channels/{channel_id}/messages`) accept
action rows (`type: 1`) containing buttons (`type: 2`) and string select menus (`type: 3`). Stored components
are returned by the REST API and included in gateway `MESSAGE_CREATE` / `MESSAGE_UPDATE` events.

A string select menu accepts `custom_id`, `placeholder`, `min_values`, `max_values`, and
`options[{label, value, description}]`. Validation follows Discord limits: placeholder up to 150 characters
(runes), 1–25 options, non-empty option label/value up to 100 runes each, description up to 100 runes,
`min_values` 0–25, `max_values` 1–25, and `min_values <= max_values` (both default to 1). A select menu must
be the only component in its action row.

The Web PWA and the Flutter client render both component types. A single-select menu submits as soon as an
option is chosen; a menu with `max_values > 1` lets the user choose multiple options and submit them together.
Button behavior is unchanged. Bot posts containing interactive components are shown as "awaiting" at the
top of the list, and editing the message clears the awaiting state.

Interaction requests from the PWA and Flutter clients use `POST /api/messages/{id}/interact`:

- Button: `{"custom_id":"..."}` (no `values` field).
- String select: `{"custom_id":"...","values":["0","2"]}`. The server rejects unknown components, empty
  selections, values not present in the component's options, duplicates, and counts outside
  `min_values`–`max_values` with `400` and a machine-readable `error`.
- The Bot receives `INTERACTION_CREATE` (`type: 3`) with `data.component_type: 3` and `data.values: [...]`
  for selects. Buttons keep `data.component_type: 2` and omit `values`. Interaction records persist
  `component_type` and the selected values in `bot_interactions`.

Option values are opaque strings chosen by the Bot. For example, a Bot may use action `v` in `custom_id` and
0-based option positions (`"0"`, `"1"`, ...) as values and receive the selected positions through `values`.

### Misskey webhook

Point a Misskey user webhook (Settings > Webhook) straight at `<WEBHOOK_URL>/misskey` — no relay needed. The
same `id`/`token` auth as the Discord-compatible endpoint applies (Misskey's own `X-Misskey-Hook-Secret` isn't
checked). Supported event types: `mention`, `reply`, `renote`, `note`, `follow`, `followed`, `unfollow`. Each
delivery becomes one embed (author = the Misskey user with avatar/profile link, title = event label, url = note
permalink); unsupported/future event types get a `400` so Misskey's delivery log shows the failure instead of
silently dropping it.

```bash
curl -X POST "$WEBHOOK_URL/misskey" \
  -H 'Content-Type: application/json' \
  -d '{"server":"https://misskey.example","type":"mention","createdAt":1700000000000,"body":{"note":{"id":"abc","text":"@you hi","createdAt":"2023-11-14T22:13:20.000Z","user":{"username":"alice","name":"Alice"}}}}'
```

### App sign-in (app auth and device tokens)

Apps that can handle the custom scheme `noticord://auth` sign in through the browser and receive a device token.

1. The app opens `GET /app-auth?redirect_uri=noticord://auth&state=<string>`. If you are not signed in, it
   redirects to the normal login screen (password / passkey) and returns to this flow after sign-in.
2. When signed in, it answers `302` to `noticord://auth?code=<code>&state=<original state>`. Only
   `noticord://auth` is accepted as `redirect_uri`. Codes are single-use, expire after 5 minutes, and only
   their hash is stored in the DB.
3. The app posts `{"code":"...","device_name":"..."}` to `POST /api/app-auth/exchange` and receives
   `{"token":"...","device_id":"..."}`. `device_name` is optional and used in the device list. The token is
   returned only in this response and only its hash is stored in the DB. Expired, reused, or invalid codes
   return `400` with `{"error":"invalid_code"}`.

After that, `Authorization: Bearer <device token>` authenticates the admin API (`/api/...`, including the
`/api/events` SSE stream) with the same privileges as a session. Bearer auth does not use cookies, so the CSRF
checks (Origin / Sec-Fetch-Site) do not apply to it. It is separate from the Bot API token (`Bot <token>` on
`/api/v10`) and the two cannot be mixed.

Linked devices are listed in the **Devices** tab of Settings (name, issued at, last used) and can be revoked there.
A revoked token stops working immediately. The last-used time is updated on authentication, but only when
more than an hour has passed since the last update to keep writes down.

### Editing / deleting messages (Discord-compatible)

Just like Discord webhooks, you can edit or delete later using the `id` (message_id) returned with `?wait=true`.
The URL is simply the issued Webhook URL plus `/messages/<message_id>`.

```bash
# Send and capture the message_id
MID=$(curl -s -X POST "$WEBHOOK_URL?wait=true" \
  -H 'Content-Type: application/json' \
  -d '{"content":"Working…"}' | jq -r .id)

# Edit (replaces content/embeds; no notification is re-sent)
curl -X PATCH "$WEBHOOK_URL/messages/$MID" \
  -H 'Content-Type: application/json' \
  -d '{"content":"✅ Done"}'

# Get / delete
curl "$WEBHOOK_URL/messages/$MID"
curl -X DELETE "$WEBHOOK_URL/messages/$MID"
```

- `PATCH` … fully replaces `content` / `embeds` and attachments. To retain an existing image, include its returned attachment `id` in `attachments`; include `files[n]` to add an image. Omitting `attachments` removes existing images. `username` / `avatar_url` are updated only when provided. Returns `200` with the message.
- `GET` … returns the message object.
- `DELETE` … `204 No Content`.
- Edits/deletes are reflected **in place via SSE** on the open screen (edits don't re-notify, same as Discord).
- You cannot edit/delete messages sent by another webhook (`404 Unknown Message`).

## Operations notes

- **Data**: everything, including accepted image bytes, sessions and passkeys, lives in `./data/noticord.db` (SQLite, WAL). Backup = just copy that file. Image storage grows with retained history.
- **Login and passkeys**: only the Argon2id PHC hash is stored in the environment. Sessions, passkeys and WebAuthn ceremonies live in the DB. Passkeys require `NOTICORD_ORIGIN` (an HTTPS origin) and HTTPS in the browser; without it password login still works.
- **History retention**: latest 1000 messages by default (`KeepMessages` in `internal/config`).
- **VAPID keys**: generated on admin's first start and stored in the DB. Losing the keys invalidates existing
  subscriptions, so keep `./data`.
- **UI language**: choose `en` / `ja` with `NOTICORD_LANG` (default `en`). It is fixed at server start and
  passed to the PWA via `/api/me`.
- **Outbound requests**: admin only connects to public internet addresses. Connections to loopback, private,
  link-local and tailnet (`100.64.0.0/10`) addresses are refused at connect time (so DNS tricks don't help),
  redirects are not followed, and proxy environment variables are ignored.
  - *Web Push*: `/api/subscribe` accepts only `https://` endpoints with a host name (no IP literals) on port 443.
    Each push is cut off after 10 s and all devices are pushed in parallel, so one unresponsive endpoint
    cannot hold up the webhook response or the other devices.
  - *Images*: the PWA never loads external images itself (CSP `img-src 'self' data:`). `avatar_url` and
    embed images (`image` / `thumbnail` / `author.icon_url` / `footer.icon_url`) are fetched by admin through
    a signed `/api/media` proxy (PNG / JPEG / GIF / WebP, up to 8 MiB) and relayed. Images hosted on
    private / tailnet addresses are therefore not shown (the avatar falls back to its initial).
- **iOS**: Web Push works only when the PWA is added to the Home Screen (iOS 16.4+).
- **Icon**: `web/static/icon.svg`. To use a PNG, replace it and update `web/static/manifest.json`.

## Development

```bash
# Generate a password hash, then export the required settings.
go run ./cmd/admin hash-password
export NOTICORD_ADMIN_USERNAME=admin
export NOTICORD_ADMIN_PASSWORD_HASH='$argon2id$...'
export NOTICORD_LISTEN=127.0.0.1:8080
# Optional: NOTICORD_ORIGIN=http://localhost:8080 enables passkeys in local development.
go run ./cmd/admin
docker build -f Dockerfile.admin -t noticord-admin .
```

Directories:

```
cmd/admin          core process (PWA serving + admin API + UDS ingest)
internal/db        SQLite (modernc, pure Go) · tokens/subscriptions/history/VAPID
internal/ingest    Discord-compatible ingest handler (mounted on the UDS server)
internal/discord   payload parsing incl. embeds
internal/push      Web Push (VAPID) sending
internal/egress    outbound guard (public addresses only, no redirects, timeouts)
internal/config    environment variables
web/static         PWA (index.html / app.js / sw.js / manifest / icon)
```

UI strings are centralized in the `I18N` object (`en` / `ja`) at the top of `web/static/app.js`. In HTML,
translatable targets are marked with `data-i18n` / `data-i18n-ph` / `data-i18n-title` attributes and swapped in at startup.
