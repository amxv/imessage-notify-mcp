# imessage-notify-mcp

Let your agents text you on iMessage, and text them back.

A remote MCP server with one tool, **Send iMessage** (`send_imessage`). Add it to ChatGPT or Claude, then say "text me on iMessage when you're done". Messages go through the [Linq API](https://docs.linqapp.com/channel/imessage). When you reply in that chat, your reply goes to your ChatGPT dot through [dm-dot](https://github.com/amxv/dm-dot).

- **Only you:** your number is set on the server, so agents can't text anyone else.
- **iMessage only:** a message never falls back to SMS. If iMessage can't deliver it, the agent is told.
- **Replies:** your messages reach your dot, show as Read once it has them, and the typing dots appear while it answers. Swipe replies include the message you're replying to, and the dot can answer in the same thread.
- **No secret in the URL:** sign-in is [keymaster](https://github.com/amxv/keymaster) OAuth with your passkey.

Once deployed, the site and docs are at `https://your-project.vercel.app` and the MCP endpoint is `https://your-project.vercel.app/mcp`.

## Connect

Add your MCP endpoint, such as `https://your-project.vercel.app/mcp`, with OAuth and leave the client ID and secret empty. The first time, approve the new server on keymaster with your passkey.

- **ChatGPT:** Plugins → Add (+) → Add custom MCP server.
- **Claude:** Customize → Connectors → Add custom connector. Set **Send iMessage** to **Always allow**.
- **Claude Code:** `claude mcp add --transport http imessage https://your-project.vercel.app/mcp`, then `/mcp` to sign in.

## Self-host

1. **Linq:** create an account with a phone line at [dashboard.linqapp.com](https://dashboard.linqapp.com) and generate an API token under API tooling.
2. **Vercel:** set these Production environment variables with `printf '%s' VALUE | vercel env add NAME production`:

   | Variable | Value |
   | --- | --- |
   | `KEYMASTER_URL` | Your [keymaster](https://github.com/amxv/keymaster) server |
   | `MCP_RESOURCE_URL` | This server's `/mcp` URL |
   | `LINQ_API_KEY` | Linq API token |
   | `IMESSAGE_RECIPIENT` | Your number (`+14155550123`) or Apple ID email |
   | `DM_DOT_API_URL` | Your [dm-dot](https://github.com/amxv/dm-dot) API URL (for replies) |
   | `DM_DOT_REST_API_KEY` | dm-dot's REST key (for replies) |
   | `LINQ_WEBHOOK_SECRET` | Signing secret from step 3 (for replies) |

3. **Replies:** subscribe your line to Linq's `message.received` webhook. Save the `signing_secret` from the response as `LINQ_WEBHOOK_SECRET`; Linq shows it only once.

   ```sh
   curl -X POST https://api.linqapp.com/api/partner/v3/webhook-subscriptions \
     -H "Authorization: Bearer $LINQ_API_KEY" -H 'Content-Type: application/json' \
     -d '{"target_url":"https://YOUR-HOST/linq/webhook?version=2026-02-03","subscribed_events":["message.received"],"phone_numbers":["+1YOURLINQLINE"]}'
   ```

4. **Deploy:** pushes to `main` deploy through the Deploy GitHub Actions workflow. Check the result with `keymaster doctor https://YOUR-HOST/mcp --keymaster $KEYMASTER_URL`.

The [docs](docs/src/content/docs/) cover the architecture and deployment in more detail.

## Development

```sh
make check                                      # Go tests and vet
make docs-install && make docs-check && make docs-build
```

- `api/mcp.go`: the Vercel Go Function, which imports `pkg/server`.
- `pkg/server/tools.go`: the `send_imessage` tool. `linq.go` sends through Linq.
- `pkg/server/inbound.go`: the Linq webhook that forwards your messages to dm-dot.
- `docs/`: the Astro + ZueDocs site (landing page and docs).

Licensed under Apache-2.0.
