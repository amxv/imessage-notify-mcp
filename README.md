# imessage-notify-mcp

A remote MCP server with one tool, **Send iMessage** (`send_imessage`), that texts you over iMessage through the [Linq Partner API](https://docs.linqapp.com/channel/imessage). Add it to ChatGPT or Claude, then tell any agent "text me on iMessage when you're done".

- The recipient (you) and the Linq token come from server environment variables. The tool takes only `text`, so no agent can message anyone else.
- `text` must be 1 to 10,000 characters, Linq's limit for a text part. Linq counts UTF-16 code units, so some emoji count as 2. Longer or empty text is rejected before anything is sent.
- Messages go over iMessage only: the server sets Linq's `preferred_service` to `iMessage`, so a message that can't go over iMessage fails (and the agent is told) instead of arriving as SMS. Without it, Linq sent this chat's texts over SMS.
- Replies come back: when you text the line, the server forwards your message to your ChatGPT dot through [dm-dot](https://github.com/amxv/dm-dot). A swipe reply arrives with the message it quotes, and the dot can answer in the same thread by passing `reply_to` to `send_imessage`, which iMessage shows as a reply quoting your message.
- The server is protected by keymaster OAuth. The URL carries no secret: assistants connect to the plain URL and you approve them with your passkey.

Production: the landing page and docs are at `https://imessage-mcp.ashray.xyz` and the MCP endpoint is `https://imessage-mcp.ashray.xyz/mcp`, all from the Vercel project `imessage-notify-mcp` in the `zue` team.

## Setup

### 1. Linq (one time)

1. Create a Linq account at [dashboard.linqapp.com](https://dashboard.linqapp.com) and make sure a sending phone line is assigned to it.
2. Generate an API token: **[API tooling](https://dashboard.linqapp.com/api-tooling) → API → Overview → Generate new token**.
3. Optional: give the line a name and photo with a [contact card](https://docs.linqapp.com/channel/imessage/guides/contact-cards) (`POST /v3/contact_card`), then save the Linq number as a contact on your iPhone so the texts show a name.

### 2. Environment variables

Set these in the Vercel project's **Production** environment:

| Variable | Value |
| --- | --- |
| `KEYMASTER_URL` | `https://api.keymaster.ashray.xyz` (already set) |
| `MCP_RESOURCE_URL` | `https://imessage-mcp.ashray.xyz/mcp` (already set) |
| `LINQ_API_KEY` | Your Linq API token |
| `IMESSAGE_RECIPIENT` | Your number in E.164 form, such as `+14155550123`, or your Apple ID email |
| `LINQ_WEBHOOK_SECRET` | The `whsec_` signing secret of the Linq webhook subscription (replies only, see below) |
| `DM_DOT_API_URL` | Your dm-dot API, such as `https://dm-dot.vercel.app` (replies only) |
| `DM_DOT_REST_API_KEY` | dm-dot's REST key, the one `dm-dot configure` stores (replies only) |

From this repository (it is linked to the Vercel project), using `printf` so no newline sneaks in:

```sh
printf '%s' 'YOUR_LINQ_TOKEN' | vercel env add LINQ_API_KEY production
printf '%s' '+14155550123' | vercel env add IMESSAGE_RECIPIENT production
vercel --prod --yes   # environment changes apply on the next deployment
```

Without the keymaster settings every request gets 503. Without the Linq settings the tool answers with a configuration error and sends nothing. Without the three reply settings the webhook answers 503 and nothing is forwarded.

To forward replies, subscribe the line to `message.received` once. The response carries the signing secret, which Linq never shows again, so store it as `LINQ_WEBHOOK_SECRET` straight away:

```sh
curl -sS -X POST https://api.linqapp.com/api/partner/v3/webhook-subscriptions \
  -H "Authorization: Bearer $LINQ_API_KEY" -H 'Content-Type: application/json' \
  -d '{"target_url":"https://imessage-mcp.ashray.xyz/linq/webhook?version=2026-02-03","subscribed_events":["message.received"],"phone_numbers":["+1YOURLINQLINE"]}'
```

Only direct messages from `IMESSAGE_RECIPIENT` reach the dot; anyone else who texts the line is ignored.

### 3. Deploy

Pushes to `main` that touch the server or the site deploy production through the Deploy GitHub Actions workflow (Vercel's own Git deployments are off); `vercel --prod --yes` still deploys from a checkout. One deployment builds the Astro site in `docs/` (served at `/` and `/docs`) and the Go Function (served at `/mcp`). The domain `imessage-mcp.ashray.xyz` is a DNS-only Cloudflare CNAME to Vercel. Check a deployment with:

```sh
go install github.com/amxv/keymaster/cmd/keymaster@latest
keymaster doctor https://imessage-mcp.ashray.xyz/mcp --keymaster https://api.keymaster.ashray.xyz
```

### 4. Connect assistants

Use the URL `https://imessage-mcp.ashray.xyz/mcp` with OAuth and leave the client ID and secret empty. The first connection shows **New server** on keymaster; approving it with your passkey adds the server.

- **ChatGPT:** Plugins → Add (+) → Add custom MCP server, choose OAuth.
- **Claude:** Customize → Connectors → Add custom connector, then set **Send iMessage** to **Always allow** so agents can text you without a prompt.
- **Claude Code:** `claude mcp add --transport http imessage https://imessage-mcp.ashray.xyz/mcp`, then `/mcp` to sign in.

## Development

Requirements: Go 1.26+ and Bun (only for the docs).

```sh
make check          # Go tests and vet
make docs-install
make docs-check     # then, serially:
make docs-build
```

- `api/mcp.go` is the only Vercel Go Function; it imports the public `pkg/server` package.
- `pkg/server/server.go` handles keymaster OAuth and stateless Streamable HTTP.
- `pkg/server/tools.go` defines `send_imessage`; `pkg/server/linq.go` validates text and calls `POST /v3/messages`; `pkg/server/inbound.go` verifies Linq webhooks and forwards your messages to dm-dot.
- Tests run offline: `keymaster.NewTestIssuer` mints tokens and a fake Linq server records what would be sent.

- `docs/` is the Astro + ZueDocs site: the landing page is `docs/src/pages/index.astro` and the articles are in `docs/src/content/docs/`.

Licensed under Apache-2.0.
