---
title: Quickstart
description: Set up Linq, configure the server and connect ChatGPT or Claude so agents can text you on iMessage.
order: 1
category: Start
summary: Linq setup, environment variables and connecting assistants.
---

imessage-notify-mcp is a remote MCP server with one tool, **Send iMessage** (`send_imessage`). An agent calls it with message text and the server texts you through the [Linq Partner API](https://docs.linqapp.com/channel/imessage).

## One-time setup

1. Create a Linq account with a sending line and generate an API token under **API tooling → API → Overview**.
2. Set `LINQ_API_KEY` and `IMESSAGE_RECIPIENT` (your E.164 number or Apple ID email) in the Vercel Production environment, next to `KEYMASTER_URL` and `MCP_RESOURCE_URL`, and redeploy.
3. To forward your replies to a ChatGPT dot, subscribe the line to Linq's `message.received` webhook at `/linq/webhook` and set `LINQ_WEBHOOK_SECRET`, `DM_DOT_API_URL` and `DM_DOT_REST_API_KEY`.
4. Add `https://imessage-mcp.ashray.xyz/mcp` to ChatGPT or Claude with OAuth and approve it on keymaster with your passkey.

The repository README has the exact commands.

## The tool

`send_imessage` takes `text`: 1 to 10,000 characters, Linq's limit for a text part (UTF-16 code units, so some emoji count as 2). The optional `reply_to` takes the Linq id of one of your messages and sends the text as a reply quoting it. The recipient is fixed by the server; a call that passes any other argument is refused.

## Replies

When you text the line, your dot receives the message with its Linq id. A swipe reply also carries the text it quotes. The dot answers with `send_imessage`, and with `reply_to` set the answer shows up quoting your message.

## Local checks

```bash
make check
```
