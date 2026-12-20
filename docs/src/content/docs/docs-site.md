---
title: Documentation site
description: Work on the landing page and these docs.
order: 7
category: Operations
summary: Where the site's pages, styles and navigation live.
---

The site is Astro with ZueDocs in `docs/`, deployed by the same Vercel project as the MCP Function.

```sh
make docs-install
make docs-dev
```

- `docs/src/pages/index.astro` is the landing page. It sits inside the ZueDocs header and footer, with its own styles in `docs/src/styles/landing.css`, scoped under `.landing`. Its colors follow the ZueDocs light and dark themes.
- `docs/src/content/docs/` holds these articles. Each sets a `category` from `docCategories` and an `order`.
- `docs/src/data/docs.ts` holds the site name, navigation, footer and categories.

Run `make docs-check` and then `make docs-build`, one after the other, before pushing.
