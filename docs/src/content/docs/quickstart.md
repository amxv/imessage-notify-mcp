---
title: Quickstart
description: Deploy your own server on Vercel, connect ChatGPT or Claude, and get your first text.
order: 1
category: Start
summary: From a Linq token to a blue bubble on your phone.
---

imessage-notify-mcp is a remote MCP server with one tool, **Send iMessage** (`send_imessage`). You run your own copy: it texts exactly one person, you, through the [Linq API](https://docs.linqapp.com/channel/imessage), and assistants sign in to it with [keymaster](https://github.com/amxv/keymaster) OAuth instead of an API key in the URL.

You need:

- A Linq account with a phone line.
- A keymaster server (self-hosted passkey OAuth for personal MCP servers).
- A Vercel account and the `vercel` CLI.

## 1. Get a Linq token

Create an account at [dashboard.linqapp.com](https://dashboard.linqapp.com) and make sure a sending line is assigned to it. Generate a token under **API tooling → API → Overview → Generate new token**.

Optional but worth it: give the line a name and photo with a [contact card](https://docs.linqapp.com/channel/imessage/guides/contact-cards), and save the Linq number as a contact on your iPhone so texts show a name.

## 2. Create the Vercel project

```sh
git clone https://github.com/amxv/imessage-notify-mcp
cd imessage-notify-mcp
vercel link --yes
```

The project gets a URL such as `https://your-project.vercel.app`. Use it, or [add a custom domain](/docs/deployment#custom-domain) first: the MCP URL you set next must be the one clients will use.

## 3. Set the environment

Use `printf` so no trailing newline ends up in a value:

```sh
printf '%s' 'https://keymaster.example.com'       | vercel env add KEYMASTER_URL production
printf '%s' 'https://your-project.vercel.app/mcp' | vercel env add MCP_RESOURCE_URL production
printf '%s' "$LINQ_API_KEY"                      | vercel env add LINQ_API_KEY production
printf '%s' '+14155550123'                        | vercel env add IMESSAGE_RECIPIENT production
```

`IMESSAGE_RECIPIENT` is your number in E.164 form or your Apple ID email. Nothing needs registering in keymaster: the first client to connect shows the server as **New server**, and approving it with your passkey adds it.

## 4. Deploy

```sh
vercel deploy --prod
keymaster doctor https://your-project.vercel.app/mcp --keymaster https://keymaster.example.com
```

`keymaster doctor` checks the metadata, the 401 challenge and the token audience. After the first deploy, pushes to `main` can deploy through GitHub Actions instead; see [Deployment](/docs/deployment).

## 5. Connect an assistant

Use your `/mcp` URL with OAuth and leave the client ID and secret empty. Sign in with your passkey and approve the server on keymaster the first time.

- **ChatGPT:** Plugins → Add (+) → Add custom MCP server, choose OAuth.
- **Claude:** Customize → Connectors → Add custom connector. Set **Send iMessage** to **Always allow** so agents can text you without a prompt.
- **Claude Code:** `claude mcp add --transport http imessage https://your-project.vercel.app/mcp`, then `/mcp` to sign in.

## 6. Try it

Ask: *"text me 'hello from my agent' on iMessage"*. A blue bubble should arrive within seconds, and the tool reports the service and delivery status Linq settled on.

Next, optionally: let your agents hear back from you with [Texting back](/docs/replies), which needs a [dm-dot](https://github.com/amxv/dm-dot) deployment, or see exactly what the tool accepts in the [tool reference](/docs/tool).
