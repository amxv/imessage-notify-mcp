---
title: Troubleshooting
description: Symptoms, causes and fixes for connecting, sending and texting back.
order: 6
category: Operations
summary: What to check when something doesn't arrive.
---

Start with the logs. Vercel keeps runtime logs for a short window on the Hobby plan, so look soon after the problem:

```sh
vercel logs                   # runtime logs, last 30 minutes
vercel logs requests          # status codes per request
```

Failed tool calls are logged as `tools/call error: ...` and webhook problems as `linq webhook: ...`. Neither ever includes a token.

## Every request answers 503

`KEYMASTER_URL` or `MCP_RESOURCE_URL` is missing. Set both and redeploy.

## An assistant can't connect

Run `keymaster doctor https://your-host/mcp --keymaster $KEYMASTER_URL`. The usual causes are a `MCP_RESOURCE_URL` that doesn't exactly match the URL you gave the client, or a first connection that is still waiting for you to approve **New server** on keymaster.

## The tool answers with a configuration error

`LINQ_API_KEY` or `IMESSAGE_RECIPIENT` is missing or malformed. The recipient must be E.164 (`+14155550123`) or an Apple ID email.

## A send fails over iMessage

Sends are iMessage only, so a recipient Linq can't reach over iMessage gets a failure, not an SMS. Check that the number is registered with iMessage and that Linq's line is healthy in the dashboard.

## ChatGPT doesn't offer `reply_to`

ChatGPT keeps the tool list it read when you connected. Refresh the connector in ChatGPT's settings, or remove and re-add it, then start a new chat.

## Replies never show Read

Read only appears once dm-dot accepts the message, so look for `linq webhook` lines in the logs:

| Log says | Cause | Fix |
| --- | --- | --- |
| `dm-dot answered HTTP 401` | Wrong dm-dot key | Set `DM_DOT_REST_API_KEY` again. A key copied from macOS Keychain must be unwrapped from `go-keyring-base64:` first. |
| `dm-dot answered HTTP 409 no_subscription` | The dot's subscription lapsed | Ask the dot to unsubscribe and subscribe again. If ChatGPT insists the old one is active, reconnect the dm-dot plugin. |
| `inbound replies not configured` (HTTP 503) | A reply setting is missing | Set the three reply variables and redeploy. |
| No `/linq/webhook` requests at all | No subscription, or the wrong URL | List subscriptions with `GET /v3/webhook-subscriptions` and check the `target_url`. |

Requests answered 401 without a log line failed the signature check: `LINQ_WEBHOOK_SECRET` doesn't match the subscription. Linq can't show the secret again, so delete the subscription, create a new one and store its secret.

## The dot gets a message twice

Linq retried a forward that was slow but did succeed. Delivery is at least once by design; see [Texting back](/docs/replies#limits).
