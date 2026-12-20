---
title: Texting back
description: Forward your replies to a ChatGPT dot through dm-dot, with swipe replies, read receipts, typing dots and threaded answers.
order: 2
category: Start
summary: Two-way iMessage with your dot.
---

Texting back is optional: without it, everything else works and agents can still text you. With replies set up, anything you text the Linq line goes to your ChatGPT dot through [dm-dot](https://github.com/amxv/dm-dot), and the dot answers with `send_imessage`.

```text
You text the line, or swipe-reply to a message
      │  Linq webhook (message.received), signed
      ▼
/linq/webhook on this server ── checks the signature and the sender
      │  dm-dot REST API
      ▼
Your ChatGPT dot ── answers with send_imessage, threaded with reply_to
```

## What you need

A dm-dot deployment with your dot subscribed to its `message.created` event. Follow dm-dot's [getting started](https://github.com/amxv/dm-dot) guide first, and keep its REST key handy.

## Set it up

1. **Subscribe the line to Linq's webhook.** The response contains `signing_secret`, which Linq shows only once:

   ```sh
   curl -X POST https://api.linqapp.com/api/partner/v3/webhook-subscriptions \
     -H "Authorization: Bearer $LINQ_API_KEY" -H 'Content-Type: application/json' \
     -d '{"target_url":"https://your-project.vercel.app/linq/webhook?version=2026-02-03",
          "subscribed_events":["message.received"],
          "phone_numbers":["+1YOURLINQLINE"]}'
   ```

2. **Add three variables** and redeploy:

   ```sh
   printf '%s' 'whsec_...'                  | vercel env add LINQ_WEBHOOK_SECRET production
   printf '%s' 'https://your-dm-dot-host'   | vercel env add DM_DOT_API_URL production
   printf '%s' "$DM_DOT_REST_API_KEY"       | vercel env add DM_DOT_REST_API_KEY production
   ```

   If you copy the dm-dot key out of macOS Keychain, where the dm-dot CLI stores it, the stored value is wrapped as `go-keyring-base64:...`. Strip the prefix and base64-decode it first, or dm-dot answers 401.

3. **Tell your dot what to do.** In the dot's own conversation:

   > Keep your dm-dot `message.created` subscription refreshed before it expires. When an event starts with "The user sent you this on iMessage", it's me texting you: handle it with your usual tools and answer with `send_imessage`, passing the `reply_to` id it gives you so your answer shows up as a reply to my message.

## What the dot receives

For a swipe reply, the dot gets something like this:

```text
The user sent you this on iMessage:

Yes, ship it

It is a swipe reply to a message sent to them through send_imessage:
> Deploy is ready. Ship it?

Answer with the send_imessage tool. To reply in this thread, quoting their message, set reply_to to "6ba7b810-9dad-11d1-80b4-00c04fd430c8".
```

Attachments arrive as labelled links. A plain text has no quote section.

## What you see

- **Read** appears under your message once dm-dot has accepted it, so Read means the dot really has it.
- **Typing dots** follow while the dot works. They clear when the answer arrives, or after about 90 seconds.
- **The answer** arrives threaded under your message when the dot passes `reply_to`.

## Limits

- Only direct messages from `IMESSAGE_RECIPIENT` are forwarded. Anyone else who texts the line, and group chats, are ignored.
- If dm-dot refuses a message (for example because the dot's subscription lapsed), Linq retries for up to an hour. After that the message is dropped; dm-dot has no queue.
- Linq delivers at least once and dm-dot has no idempotency key, so a slow forward that Linq retries can reach the dot twice.
- dm-dot subscriptions last at most seven days. If your texts stop showing Read, see [Troubleshooting](/docs/troubleshooting#replies-never-show-read).
