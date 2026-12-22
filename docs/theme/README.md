# Docs site theme

- **Stack:** VitePress (`docs/.vitepress/`)
- **Theme:** stock [VitePress default theme](https://vitepress.dev/guide/default-theme-config), light only (`appearance: false`)
- **Config, sidebar, nav, SEO head:** [`../.vitepress/config.mts`](../.vitepress/config.mts)
- **Theme entry:** [`../.vitepress/theme/index.ts`](../.vitepress/theme/index.ts) (extends default theme, imports `custom.css`, registers `Mermaid` component)
- **Public assets:** `../public/` (`robots.txt`, `llms.txt`, `images/`, favicon)
- **Commands** (run from repo root):
  - `make serve-docs`: runs `docs-sync-snippets`, `docs-sync-api-spec`, `npm ci`, and VitePress dev server at `http://127.0.0.1:8081/flagr/`
  - `make build-docs`: runs `docs-sync-snippets`, `npm ci`, and builds `docs/.vitepress/dist` (copies `api_docs/index.html` and `swagger_gen/restapi/swagger.json` to `dist/api_docs/` and updates `sitemap.xml`)
  - `make docs-sync-snippets`: copies `pkg/config/env.go` to `docs/snippets/env.go`
  - `make docs-sync-api-spec`: copies `swagger_gen/restapi/swagger.json` to the git-ignored `docs/api_docs/swagger.json` for the local ReDoc preview
- **As-built plan:** [`../plans/2026-07-14-001-vitepress-docs-seo-plan.md`](../plans/2026-07-14-001-vitepress-docs-seo-plan.md)
