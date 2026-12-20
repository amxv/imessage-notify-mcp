---
title: Tool reference
description: What send_imessage accepts, what it returns and how it fails.
order: 3
category: Reference
summary: Inputs, results and errors of send_imessage.
---

The server exposes one MCP tool.

## `send_imessage`

| Argument | Type | Notes |
| --- | --- | --- |
| `text` | string, required | 1 to 10,000 characters. Linq counts UTF-16 code units, so some emoji count as 2. Plain text; Markdown is not rendered. |
| `reply_to` | string, optional | The Linq message id (a UUID) of one of your messages. The text is sent as a threaded reply quoting it. Forwarded replies include the id to use. |

There is no recipient argument: the server always texts `IMESSAGE_RECIPIENT`, and a call with any other argument is refused.

## Results

A successful call names the settled service and the Linq message id, for example:

```text
Sent to the user over iMessage (Linq message 347d62c2-..., status delivered).
```

After sending, the server re-reads the message for a few seconds, because Linq can revise the service and status shortly after accepting it.

## Errors

The tool returns an error result, never a false success, when:

- `text` is empty or too long, or `reply_to` is not a UUID. Nothing is sent.
- The server is missing `LINQ_API_KEY` or `IMESSAGE_RECIPIENT`.
- Linq refuses the send. The error carries Linq's HTTP status, code, message, any Retry-After and the trace id, never the token.
- The message can't go over iMessage. Sends are iMessage only, so it fails rather than falling back to SMS.

## Annotations

The tool declares `readOnlyHint: true` with `destructiveHint` and `openWorldHint` explicitly `false`. These are discovery hints for clients, not permissions; MCP treats an omitted hint as true, so they are always set.
