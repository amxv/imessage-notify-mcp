---
title: Deployment
description: How one Vercel project serves the landing page, the docs and the MCP Function.
order: 3
category: Operations
summary: Vercel, the custom domain, environment variables and Git-triggered deployments.
---

## One project, one domain

The Vercel project `imessage-notify-mcp` deploys the repository root on every push to `main` and serves everything at `https://imessage-mcp.ashray.xyz`:

- `/` and `/docs`: the Astro + ZueDocs site in `docs/`. The root `vercel.json` installs it with Bun, runs `bun run build` and serves `docs/dist` as the static output.
- `/mcp` and the `/.well-known/oauth-protected-resource` paths: rewrites to the Go Function in `api/mcp.go`.

Keeping both in one project means one domain and one deployment, with no proxying between projects. Preview deployments from other branches stay off.

## Environment

Production needs **`KEYMASTER_URL`**, **`MCP_RESOURCE_URL`**, **`LINQ_API_KEY`** and **`IMESSAGE_RECIPIENT`**; environment changes apply on the next deployment. The static site reads none of them. Nothing is registered in keymaster: the first time you connect a client, keymaster marks the server **New server** and approving adds it. `MCP_RESOURCE_URL` is the exact URL you give clients:

```text
https://imessage-mcp.ashray.xyz/mcp
```

## Custom domain

`imessage-mcp.ashray.xyz` is a DNS-only Cloudflare CNAME to the record Vercel asked for.

## Checks

```bash
make check
make docs-install
make docs-check
make docs-build
```

Run the last two commands serially. The Docs GitHub Actions workflow runs `astro check` when `docs/` changes; Vercel does the real build.
