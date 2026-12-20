---
title: Deployment
description: How one Vercel project serves the site and the MCP Function, deploys from GitHub Actions, and which settings it needs.
order: 5
category: Operations
summary: Vercel, GitHub Actions, environment and domains.
---

## One project

A single Vercel project deploys the repository root. The root `vercel.json`:

- builds the Astro site in `docs/` with Bun 1.4 (run through `npx`, because Vercel's bundled Bun can't read the lockfile) and serves `docs/dist` at `/` and `/docs`;
- rewrites `/mcp`, `/linq/webhook` and the `/.well-known/oauth-protected-resource` paths to the Go Function in `api/mcp.go`;
- turns off Vercel's own Git deployments, so deploys come only from the workflow below or the CLI.

## Deploying from GitHub Actions

`.github/workflows/deploy.yml` runs the Go and Astro checks on pull requests and pushes. On a push to `main` that touches the server, the site, `vercel.json` or the workflow, it then runs `vercel deploy --prod`, which uploads the source and lets Vercel build it. Building on the runner and uploading the output breaks the Go Function's `bootstrap` symlink, so the workflow doesn't.

To set it up for your copy, create a token in Vercel scoped to the project, then:

```sh
gh secret set VERCEL_TOKEN
gh variable set VERCEL_ORG_ID --body "$(jq -r .orgId .vercel/project.json)"
gh variable set VERCEL_PROJECT_ID --body "$(jq -r .projectId .vercel/project.json)"
```

Pull requests from forks get no secrets, so they run the checks but never deploy.

## Environment

| Variable | Needed for |
| --- | --- |
| `KEYMASTER_URL`, `MCP_RESOURCE_URL` | Every MCP request. `MCP_RESOURCE_URL` is the exact `/mcp` URL clients use. |
| `LINQ_API_KEY`, `IMESSAGE_RECIPIENT` | Sending. |
| `LINQ_WEBHOOK_SECRET`, `DM_DOT_API_URL`, `DM_DOT_REST_API_KEY` | Optional: only for [texting back](/docs/replies). |

Set them in the Production environment. Changes apply on the next deployment. The static site reads none of them.

## Custom domain

Add the domain to the project with `vercel domains add your.domain.com your-project` and create the DNS record Vercel asks for (a CNAME for a subdomain). If the DNS is on Cloudflare, keep the record DNS-only so Vercel can issue the certificate. Then update `MCP_RESOURCE_URL`, the Linq webhook `target_url` and `site` in `docs/astro.config.mjs`, and redeploy.

## Checks

```sh
make check          # Go tests and vet
make docs-install
make docs-check     # run these two serially
make docs-build
```
