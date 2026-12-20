# AGENTS.md

## Project Overview

Personal website showcasing the owner's brand, image, and career (editorial + technical aesthetic), featuring a hybrid public showcase (Hero, About/Values, Featured Project Case Studies, Contact Form) and a lightweight HTMX-powered `/admin` CMS backed by SQLite.

Full product and architectural requirements live in [SPEC.md](./SPEC.md).

## Tech Stack

- **Backend:** Go (`go1.27+`, standard `net/http` with Go 1.22+ `http.ServeMux` routing)
- **Templating:** [`a-h/templ`](https://templ.guide/) (`github.com/a-h/templ`)
- **Interactivity:** Vendored [HTMX](https://htmx.org/) (`static/js/htmx.min.js`)
- **Styling:** Vanilla CSS with CSS custom properties (`static/css/`), light-first with dark mode toggle (zero Node/CSS build pipeline)
- **Database & Storage:** Pure-Go SQLite (`modernc.org/sqlite`) with embedded SQL migrations + seed data; uploaded images and resume PDF stored directly as validated SQLite BLOBs (`uploads` table) so all state lives in `site.db`
- **Markdown:** Zero-dependency pure-Go safe Markdown renderer (`internal/markdown/`) with strict HTML escaping and URL scheme validation
- **Deployment:** Multi-stage Docker single binary supporting Docker Compose profiles (`local` bind-mount, `volume` named volume, and `cloudrun` local tmpfs+Litestream emulation in `docker-compose.yml`) and serverless Google Cloud Run + Litestream GCS replication (`etc/litestream.yml`, `scripts/entrypoint.sh`, `deploy/cloudrun-service.yaml`)

## Repository Structure

- `cmd/server/` — Application entrypoint, config loading, and HTTP server wiring
- `internal/db/` — SQLite connection setup, embedded SQL migrations, and initial seed loader
- `internal/store/` — Repository layer for profile, projects, contact messages, and sessions
- `internal/auth/` — Password hashing, session management, auth middleware, and CSRF protection
- `internal/markdown/` — Markdown rendering (`goldmark`) and HTML sanitization (`bluemonday`)
- `internal/handler/` — Public and `/admin` HTTP handlers (full-page and HTMX partial responses)
- `internal/view/` — `templ` layouts, public pages, admin views, and reusable components
- `static/` — Embedded static assets (vanilla CSS, vendored `htmx.min.js`, default assets)
- `.agents/` — Workspace agent rules and skills

## Core Principles

1. **Hypermedia First:** Keep state on the server and return HTML fragments with HTMX instead of building a client-side SPA.
2. **Progressive Enhancement:** Public routes must work with standard full-page requests as well as `HX-Request` partial swaps.
3. **Never Edit Generated Files:** Never manually modify `*_templ.go` files. Always edit `.templ` sources and run `templ generate`.
4. **Zero-CGO & Zero-Node Simplicity:** Keep builds pure Go (`modernc.org/sqlite`, vanilla CSS, vendored HTMX) for fast local dev and minimal Docker images.
5. **Security by Default:** Parameterized SQL queries, `HttpOnly`/`SameSite=Lax` admin sessions, CSRF checks on mutations, sanitized Markdown, validated uploads, and contact form honeypot + rate limiting.
6. **Spec-Driven Changes:** Keep [SPEC.md](./SPEC.md) up to date when architectural or content decisions change.

## Common Commands

```bash
# Generate Go code from .templ files
go tool templ generate   # or: templ generate

# Format templates and Go code
go tool templ fmt .      # or: templ fmt .
gofmt -w .

# Run static analysis and tests
go vet ./...
go test -race ./...

# Build and run the server
go build -o bin/server ./cmd/server
./bin/server
```

## Agentic Customizations

- **Rules:**
  - [.agents/rules/go-templ.md](.agents/rules/go-templ.md) — Go & `a-h/templ` conventions
  - [.agents/rules/htmx.md](.agents/rules/htmx.md) — HTMX patterns and progressive enhancement rules
  - [.agents/rules/sqlite-security.md](.agents/rules/sqlite-security.md) — SQLite, admin auth, uploads, and Markdown sanitization rules
- **Skills:**
  - [.agents/skills/templ-component/SKILL.md](.agents/skills/templ-component/SKILL.md) — Adding or updating a `templ` view/partial and its handler
  - [.agents/skills/verify-site/SKILL.md](.agents/skills/verify-site/SKILL.md) — Regenerating templates, vetting, testing, and building the site
