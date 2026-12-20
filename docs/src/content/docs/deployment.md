---
title: Deployment
description: How the MCP Function and optional ZueDocs site deploy to Vercel.
order: 3
category: Operations
summary: Vercel, the custom domain, environment variables and Git-triggered deployments.
---

## API Vercel project

The Vercel project `imessage-notify-mcp` deploys the repository root with Framework Preset **Other**. The root `vercel.json` maps `/mcp` to the Go Function under `api/mcp.go` and limits Git auto-deployments to `main`.

Production needs **`KEYMASTER_URL`**, **`MCP_RESOURCE_URL`**, **`LINQ_API_KEY`** and **`IMESSAGE_RECIPIENT`**; environment changes apply on the next deployment. Nothing is registered in keymaster: the first time you connect a client, keymaster marks the server **New server** and approving adds it. `MCP_RESOURCE_URL` is the exact URL you give clients:

```text
https://imessage-mcp.ashray.xyz/mcp
```

Test the MCP initialization handshake and verify that unauthenticated requests get 401 before connecting a client.

## Documentation project

If desired, create a separate Vercel project from the same Git repository and set Root Directory to **`docs`** and Framework Preset to **Astro**. `docs/vercel.json` configures the isolated Bun installation and Astro build. The docs project doesn't need access to MCP credentials.

## Custom domains

`imessage-mcp.ashray.xyz` is a DNS-only Cloudflare CNAME to the record Vercel asked for. A docs host, if added, belongs to the separate docs project.

## Local checks

```bash
make check
make docs-install
make docs-check
make docs-build
```

Run the last two commands serially.
