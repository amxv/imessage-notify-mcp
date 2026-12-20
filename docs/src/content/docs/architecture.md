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

`send_imessage` accepts only `text`. Its schema advertises Linq's 10,000 character limit, and `pkg/server/linq.go` checks the same limit in UTF-16 code units (how Linq counts) before calling Linq. The recipient and token come from `IMESSAGE_RECIPIENT` and `LINQ_API_KEY`, so an agent can only ever text the owner.

The server uses `POST /v3/messages` without a `from` number: Linq picks the sending line and reuses the existing chat with the recipient. Each send sets `preferred_service: "iMessage"`. Linq marks that field deprecated, but it is the only way to forbid a downgrade: without it, Linq auto-selected SMS for this chat even though the recipient has iMessage. A message that can't go over iMessage fails, and the tool reports the failure instead of claiming success. After sending, the tool re-reads the message for a few seconds so it reports the settled service and delivery status. Linq errors (rate limits, bad tokens) come back as tool errors with Linq's code, message and trace ID, never the token.

**Important for Vercel:** Go Functions compile under a generated handler package. Import application code from a public Go package such as `pkg/server`, not directly from a Go `internal/` package. The generated handler can't satisfy Go's internal-import restriction, even though a local Go build can.

## Boundaries

Keep the entrypoint small, authentication separate, and real application logic in small Go packages. Tests run offline against a fake Linq server and an in-memory keymaster issuer.
