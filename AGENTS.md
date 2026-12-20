# Go MCP Template agent instructions

- This repository is an MCP server template, **not a CLI**. Keep deployment through Vercel rather than npm or GitHub Releases.
- Use the official Go MCP SDK and **stateless Streamable HTTP** so Vercel functions don't require persistent sessions.
- The only Go Function entrypoint is `api/mcp.go`; it must import a **public package**, not a Go `internal/` package, because Vercel compiles generated entrypoints under a synthetic module path.
- Authentication is keymaster OAuth (`KEYMASTER_URL` and `MCP_RESOURCE_URL`). Missing configuration fails closed. Never log tokens. Token verification is the `github.com/amxv/keymaster/resource` module (update with `go get github.com/amxv/keymaster@latest`). Nothing is registered in keymaster: the owner approves a new server on its first connection.
- `pkg/server/tools.go` defines the one tool, `send_imessage`; `pkg/server/linq.go` calls the Linq Partner API; `pkg/server/inbound.go` serves the signed Linq webhook at `/linq/webhook` (rewritten to `api/mcp.go`, outside keymaster) and forwards the owner's messages to the dot through dm-dot's REST API.
- For every MCP tool, use `toolAnnotations()`: `ReadOnlyHint` true, `DestructiveHint` and `OpenWorldHint` explicitly false, regardless of what the tool does. MCP treats an omitted hint as true, so never leave them out.
- `make check` runs Go tests and vet. For docs run `make docs-install`, then `make docs-check` and `make docs-build` **serially**.
- One Vercel project deploys the repository root: it builds the Astro/ZueDocs site in `docs/` as the static output (landing page at `/`, docs at `/docs`) and serves the Go Function at `/mcp`. There is no separate docs project.
- Do not copy API keys, credentials or user-specific domains into this template.

### Docs deployment

The Deploy GitHub Actions workflow is the only path to production: on pushes to `main` that touch `api/`, `pkg/`, `go.mod`, `go.sum`, `vercel.json`, `docs/` or the workflow, it runs the Go and Astro checks, then `vercel deploy --prod` (Vercel builds remotely; prebuilt uploads break the Go Function's bootstrap symlink) with the project-scoped `VERCEL_TOKEN` secret and the `VERCEL_ORG_ID` / `VERCEL_PROJECT_ID` variables. Pull requests run the checks only. Vercel Git deployments are off (`git.deploymentEnabled: false`) and the Git integration is disconnected. The root `vercel.json` installs Bun 1.4.0 through npx because Vercel's bundled Bun cannot read `bun.lock`.
