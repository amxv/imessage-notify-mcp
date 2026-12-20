---
title: Documentation site
description: Work on the Astro/ZueDocs site that serves the landing page and docs.
order: 4
category: Operations
summary: Landing page, docs content and navigation.
---

The site lives in `docs/` and is built by the same Vercel project as the MCP Function (see Deployment).

```bash
make docs-install
make docs-dev
```

- `docs/src/pages/index.astro` is the landing page. It has its own look (styles in `docs/src/styles/landing.css`) and does not use the ZueDocs layout.
- `docs/src/content/docs/` holds the articles; they use the ZueDocs shell.
- `docs/src/data/docs.ts` holds the site name, navigation and footer.

Run `make docs-check` then `make docs-build` **sequentially** before merging changes.
