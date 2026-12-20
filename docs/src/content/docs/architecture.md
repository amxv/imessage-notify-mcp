---
title: Architecture
description: Where each responsibility lives, how requests flow, and the decisions behind them.
order: 4
category: Design
summary: The pieces, the flows and why they are built this way.
---

## The pieces

| Path | Responsibility |
| --- | --- |
| `api/mcp.go` | The only Vercel Go Function. Hands every request to `pkg/server`. |
| `pkg/server/server.go` | HTTP entry: keymaster OAuth for `/mcp`, routing `/linq/webhook` to the inbound handler, security headers. |
| `pkg/server/tools.go` | The `send_imessage` tool, its schema and annotations, and logging of failed calls. |
| `pkg/server/linq.go` | Linq calls: validate, send, re-read, read receipts and typing. |
| `pkg/server/inbound.go` | The Linq webhook: signature check, owner filter, message formatting, forwarding to dm-dot. |
| `docs/` | The Astro + ZueDocs site: landing page and these docs. |

Tests run offline against a fake Linq server, a fake dm-dot and keymaster's in-memory test issuer.

## Sending

```text
ChatGPT, Claude or another MCP client
   │  POST /mcp   Authorization: Bearer <keymaster token>
   ▼
pkg/server/server.go   verify the token (audience MCP_RESOURCE_URL)
   ▼
pkg/server/tools.go    send_imessage
   ▼
pkg/server/linq.go     POST /v3/messages, then GET /v3/messages/{id}
```

## Replies

```text
You text the Linq line
   │  POST /linq/webhook   Standard Webhooks signature
   ▼
pkg/server/inbound.go  verify, keep only the owner's direct messages
   │  GET /v3/messages/{reply_to} for a swipe reply's quote
   ▼  POST /v1/messages to dm-dot
your ChatGPT dot       then POST /v3/chats/{id}/read and /typing
```

## Decisions

**Stateless MCP.** The official Go SDK serves Streamable HTTP in stateless mode with JSON responses, so any function instance can answer any request and Vercel needs no sessions. The tool list is static, so `listChanged` stays off and no client holds a long-lived stream open.

**keymaster instead of a key in the URL.** Clients discover keymaster from `/.well-known/oauth-protected-resource` and the owner approves each one with a passkey. Tokens are verified offline against keymaster's published keys. Missing configuration fails closed with 503.

**The recipient is configuration, not an argument.** The tool only takes words, so a confused or hostile agent can't text anyone else.

**iMessage only.** Each send sets Linq's `preferred_service` to `iMessage`. Linq marks the field deprecated, but without it Linq picked SMS for a recipient who has iMessage. With it, a send that can't go over iMessage fails and the agent is told.

**Report what Linq settled on.** Linq can revise the service and status just after accepting a send, so the tool re-reads the message for a few seconds before answering.

**One function, two doors.** The webhook is a rewrite to the same Go Function, outside keymaster, and authenticated by Linq's HMAC signature (five-minute replay window) instead. Only direct messages from `IMESSAGE_RECIPIENT` go further, since anyone can text the line.

**Signals follow delivery.** The chat is marked Read, and typing dots start, only after dm-dot accepts the message, so Read means the dot has it. Those two calls are cosmetic: their failures are logged, not retried.

**Let Linq retry.** A dm-dot failure answers 502 and missing settings answer 503, so Linq redelivers for up to an hour. That makes delivery at least once; there is no store for deduplication.

**Public package for Vercel.** Vercel compiles Go Functions under a generated module path that can't import a Go `internal/` package, so the server lives in `pkg/server`.
