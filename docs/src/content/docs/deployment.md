---
title: Deployment
description: How one Vercel project serves the landing page, the docs and the MCP Function.
order: 3
category: Operations
summary: Vercel, the custom domain, environment variables and Git-triggered deployments.
---

## One project, one domain

The Vercel project `imessage-notify-mcp` serves everything at `https://imessage-mcp.ashray.xyz`:

- `/` and `/docs`: the Astro + ZueDocs site in `docs/`. The root `vercel.json` installs it with Bun, runs `bun run build` and serves `docs/dist` as the static output.
- `/mcp` and the `/.well-known/oauth-protected-resource` paths: rewrites to the Go Function in `api/mcp.go`.

Keeping both in one project means one domain and one deployment, with no proxying between projects.

## GitHub Actions deploys

The Deploy workflow (`.github/workflows/deploy.yml`) is the only way production changes. On a push to `main` that touches the server, the site, `vercel.json` or the workflow, it runs the Go and Astro checks, then runs `vercel deploy --prod`, which uploads the source and lets Vercel build it. (Uploading a build made on the runner breaks the Go Function's `bootstrap` symlink.) Pull requests run the checks only, and pushes that change nothing deployable (a README edit) request no deployment. Vercel's own Git deployments are switched off.

The workflow uses a project-scoped `VERCEL_TOKEN` secret and the `VERCEL_ORG_ID` and `VERCEL_PROJECT_ID` repository variables.

## Environment

Production needs **`KEYMASTER_URL`**, **`MCP_RESOURCE_URL`**, **`LINQ_API_KEY`** and **`IMESSAGE_RECIPIENT`**, plus **`LINQ_WEBHOOK_SECRET`**, **`DM_DOT_API_URL`** and **`DM_DOT_REST_API_KEY`** for forwarding replies to the dot; environment changes apply on the next deployment. The static site reads none of them. Nothing is registered in keymaster: the first time you connect a client, keymaster marks the server **New server** and approving adds it. `MCP_RESOURCE_URL` is the exact URL you give clients:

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

Run the last two commands serially.
