---
title: Architecture
description: Understand the Go Function, auth middleware, stateless MCP transport and the Linq call.
order: 2
category: Design
summary: Where each responsibility lives and why.
---

## Request flow

```text
ChatGPT or another MCP client
       │
       ▼ POST /mcp  (Authorization: Bearer <keymaster token>)
Vercel Go Function        api/mcp.go
       │
       ▼
Authentication + HTTP    pkg/server/server.go
       │
       ▼
Stateless MCP server     pkg/server/tools.go   send_imessage
       │
       ▼ POST /v3/messages (Authorization: Bearer LINQ_API_KEY)
Linq Partner API         pkg/server/linq.go
```

The code uses the official `github.com/modelcontextprotocol/go-sdk/mcp` implementation. Streamable HTTP is **stateless** with JSON responses, so any Vercel function instance can handle any request.

The tool catalog is static, so it explicitly leaves `tools.listChanged` disabled. This preserves tool discovery and listing without inviting a long-lived `subscriptions/listen` request. The Go SDK can open an SSE stream for that POST even with JSON responses enabled. Only set `ListChanged: true` for a catalog that changes at runtime, and host it where long-lived requests are supported.

Requests need a keymaster access token whose audience is `MCP_RESOURCE_URL` issued by `KEYMASTER_URL`, verified offline against keymaster's published keys. Missing configuration returns HTTP 503; an absent or invalid token returns HTTP 401 with a `WWW-Authenticate` challenge pointing at `/.well-known/oauth-protected-resource/mcp`. Responses include no-store and no-referrer headers.

## Sending

`send_imessage` accepts `text` and an optional `reply_to`. Its schema advertises Linq's 10,000 character limit, and `pkg/server/linq.go` checks the same limit in UTF-16 code units (how Linq counts) before calling Linq. The recipient and token come from `IMESSAGE_RECIPIENT` and `LINQ_API_KEY`, so an agent can only ever text the owner.

The server uses `POST /v3/messages` without a `from` number: Linq picks the sending line and reuses the existing chat with the recipient. Each send sets `preferred_service: "iMessage"`. Linq marks that field deprecated, but it is the only way to forbid a downgrade: without it, Linq auto-selected SMS for this chat even though the recipient has iMessage. A message that can't go over iMessage fails, and the tool reports the failure instead of claiming success. After sending, the tool re-reads the message for a few seconds so it reports the settled service and delivery status. Linq errors (rate limits, bad tokens) come back as tool errors with Linq's code, message and trace ID, never the token.

With `reply_to` (a Linq message id) the send carries `message.reply_to`, so iMessage shows it as a threaded reply quoting that message. The id must be a UUID; Linq refuses ids from another chat.

## Replies to the dot

```text
You text the Linq line (or swipe-reply to a message)
       │
       ▼ POST /linq/webhook  (Standard Webhooks signature)
Vercel Go Function        api/mcp.go → pkg/server/inbound.go
       │  GET /v3/messages/{reply_to}  for a swipe reply's quoted text
       ▼ POST /v1/messages  (Authorization: Bearer DM_DOT_REST_API_KEY)
dm-dot → your ChatGPT dot (message.created event)
```

A Linq webhook subscription for `message.received` on the line posts to `/linq/webhook`, which Vercel rewrites to the same Go Function; the route bypasses keymaster and is authenticated by the signature instead. `pkg/server/inbound.go` checks the HMAC against `LINQ_WEBHOOK_SECRET` and rejects timestamps more than five minutes off. It forwards only direct, inbound messages whose sender is `IMESSAGE_RECIPIENT`, since anyone can text the line.

The dot receives the text (attachments as labelled links), the quoted part of the message a swipe reply points at, and the Linq id to pass as `reply_to` to answer in the thread. Once dm-dot accepts it, the server marks the chat read (`POST /v3/chats/{id}/read`) and starts the typing indicator (`POST /v3/chats/{id}/typing`), so iMessage shows a read receipt and then the typing dots while the dot answers. The dots clear when the answer is sent or after about 90 seconds; failures of either call are only logged. A dm-dot failure returns 502 so Linq retries for up to an hour; a missing setting returns 503. Linq delivers at least once and dm-dot has no idempotency key, so a retry after a slow but successful forward can reach the dot twice.

**Important for Vercel:** Go Functions compile under a generated handler package. Import application code from a public Go package such as `pkg/server`, not directly from a Go `internal/` package. The generated handler can't satisfy Go's internal-import restriction, even though a local Go build can.

## Boundaries

Keep the entrypoint small, authentication separate, and real application logic in small Go packages. Tests run offline against a fake Linq server and an in-memory keymaster issuer.
