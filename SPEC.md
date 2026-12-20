# Personal Website Specification

## 1. Identity & Positioning
- **Name / Brand:** Fictional placeholder seed persona (`Elena Vance` on first boot; fully editable via `/admin`)
- **Tagline / Role:** Fictional placeholder seed tagline (`Staff Distributed Systems & Platform Engineer`; fully editable via `/admin`)
- **Target Audience:**
  - Recruiters & hiring managers
  - Peers & the engineering/builder community
- **Primary Call to Action:** Explore featured project case studies and reach out via the contact form (plus social/profile links)

## 2. Visual Direction & Personal Image
- **Aesthetic & Tone:** Blend of **editorial & minimal** (strong typography, generous whitespace, photography-forward) and **technical & crisp** (subtle grid/hairline borders, monospace metadata accents, developer-centric clarity).
- **Theme / Color Palette:** Light-first with a Dark/Light theme toggle that respects `prefers-color-scheme` and persists user preference (cookie or `localStorage`).
- **Photography / Portrait, Project Images & Resume PDF:** Uploaded and managed directly through `/admin`, stored directly inside SQLite (`uploads` BLOB table in `site.db`) and served via `/uploads/{filename}` and `/resume.pdf` (with `ETag` caching and automatic BLOB cleanup when files are replaced or removed, keeping 100% of persistent state inside `site.db` for single-file backups and future Litestream replication).

## 3. Site Structure & Content Sections

### Public Site (Hybrid & Configurable Section Architecture)
1. **Landing Page (`GET /`):**
   - Driven dynamically by the `page_sections` SQLite table—every section's visibility, top-navbar inclusion, user-defined navbar/kicker name, heading, subtitle, and display order are configurable via click-and-drag in `/admin/sections`:
     - **Hero (`hero`):** Personal portrait, availability pill, name/positioning statement, intro, primary CTAs, optional Resume PDF button, and social links.
     - **Quantitative Impact Strip (`impact`):** Key career metrics bar (`1.4M/s`, `52%`, `99.999%`, `<15ms`).
     - **About & Values (`about`):** Narrative Markdown bio and core engineering values.
     - **Career Timeline (`experience`):** Structured Work Experience and Education entries with Markdown highlights.
     - **Capabilities & Credentials (`skills`):** Categorized technical skill groups alongside formal certifications and degrees (e.g., GCP Certified).
     - **Projects & Case Studies (`projects`):** Filterable (`All`, `Featured`, and tag pills) project cards.
     - **Field Leadership, Conferences & Training (`speaking`):** Embedded customer consultation, conference representation, and operator trainings.
     - **Writing, Research & Field Notes (`writing`):** Articles, thesis summaries, and engineering notes.
     - **Endorsements (`testimonials`):** Colleague and stakeholder quotes (hidden by default until enabled in `/admin/sections`).
     - **Contact (`contact`):** Inline contact form (`POST /contact`) with honeypot + per-IP rate limiting.
     - **Custom Sections (`custom`):** Arbitrary user-created Markdown sections positioned anywhere in the page flow.
2. **Project / Case Study Detail View (`GET /projects/{slug}`) & Writing Detail View (`GET /writing/{slug}`):**
   - Full case study / research article views with metadata, external links, and Markdown-rendered bodies (`internal/markdown/`, strict HTML escaping + URL validation).
   - Support both direct full-page loads and HTMX partial swaps (`hx-push-url="true"`) from the landing page.

### Lightweight HTMX CMS (`/admin`)
- **Authentication:**
  - `GET /admin/login`, `POST /admin/login`, `POST /admin/logout`
  - Env-var configured credentials (`ADMIN_USER`, `ADMIN_PASSWORD_HASH` using PHC-encoded `argon2id`).
  - Server-side sessions stored in SQLite (or signed `HttpOnly`, `SameSite=Lax`, `Secure` cookies) + CSRF protection on all state-changing routes.
- **Dashboard & Content Management (Top Navbar: `Inbox`, `Page Sections`, `Profile`):**
  - **Page Sections Builder (`/admin/sections`):** Click-and-drag reordering of all page sections (synchronizing both landing-page section order/numbering and top navbar links), instant HTMX Show/Hide and Navbar toggles, custom Markdown section creation, and direct entry points into every section's content manager:
    - **Impact Metrics (`/admin/impact`):** CRUD + click-and-drag ordering.
    - **Career Timeline (`/admin/experience`):** CRUD + click-and-drag ordering within Work Experience and Education.
    - **Capabilities & Credentials (`/admin/skills`):** CRUD + click-and-drag ordering for both Skill Categories and Certifications/Degrees.
    - **Projects (`/admin/projects`):** CRUD, publish/draft, feature/unfeature, Markdown preview, cover image upload/removal, and click-and-drag ordering.
    - **Field & Speaking (`/admin/speaking`):** CRUD + click-and-drag ordering.
    - **Writing & Research (`/admin/writing`):** CRUD, publish/draft, Markdown preview, and click-and-drag ordering.
    - **Endorsements (`/admin/testimonials`):** CRUD + click-and-drag ordering.
  - **Profile & Bio (`/admin/profile`):** Edit name, tagline, bio, click-and-drag reorderable Core Values and Social Links, upload/remove portrait image, and upload/remove downloadable Resume PDF (`/resume.pdf`).
  - **Contact Inbox (`/admin/messages`):** View submitted messages, filter by status (unread / read / archived), mark read/unread, archive, and delete — all via HTMX partials with out-of-band (`hx-swap-oob`) unread badge and filter count updates.

## 4. HTMX Interactivity
- **Progressive Enhancement:** Every public route renders a full HTML document on standard navigation and a targeted HTML fragment when `HX-Request: true` is present.
- **Public Interactions:**
  - Smooth project detail navigation (`hx-get="/projects/{slug}"`, `hx-target="#main-content"`, `hx-push-url="true"`) and back-to-home transitions.
  - Optional tag/category filtering on the projects grid (`GET /projects?tag=...`).
  - Contact form submission (`hx-post="/contact"`) returning inline validation errors or a success confirmation fragment.
- **Admin Interactions:**
  - Inline status toggles (mark read/archived, publish/feature project), live Markdown preview endpoint (`POST /admin/preview`), and HTMX-powered forms/deletes.

## 5. Styling, Backend & Storage
- **Backend:** Go (`go1.27+`), standard `net/http` (`http.ServeMux` method+path routing).
- **Templating:** `github.com/a-h/templ`.
- **Styling:** Vanilla CSS with CSS custom properties (`static/css/`) — zero Node.js or external CSS build tooling.
- **HTMX Delivery:** Vendored `htmx.min.js` in `static/js/` (embedded via `go:embed`).
- **Database:** Pure-Go SQLite (`modernc.org/sqlite`) with WAL mode, foreign keys enabled, embedded SQL migrations run automatically on startup, and idempotent placeholder seed data on first boot.
- **Markdown:** Zero-dependency pure-Go safe Markdown renderer (`internal/markdown/`) that escapes raw HTML and validates link schemes (`http`, `https`, `mailto`).

### Core SQLite Tables
- `profile` (singleton row: name, tagline, location, availability, hero_intro, bio_md, values_json, portrait_path, resume_path, links_json, updated_at)
- `page_sections` (id, slug, kind, nav_label, title, subtitle, body_md, enabled, show_in_nav, sort_order, updated_at)
- `impact_metrics`, `timeline_items`, `skill_groups`, `credentials`, `speaking_items`, `testimonials`
- `projects` (id, slug, title, role, timeframe, summary, body_md, cover_image_path, tags_json, repo_url, live_url, featured, published, sort_order, created_at, updated_at)
- `writing_posts` (id, slug, title, category, published_date, summary, body_md, external_url, published, sort_order, created_at, updated_at)
- `uploads` (filename, mime_type, data BLOB, size_bytes, sha256, created_at)
- `contact_messages` (id, name, email, subject, message, status [`unread`|`read`|`archived`], ip_hash, created_at)
- `sessions` (token_hash, csrf_token, expires_at, created_at)

## 6. Deployment, Hosting & Operations
- **Packaging & Dual-Mode Runtime:** Multi-stage `Dockerfile` bundling the static Go server, static `litestream` binary (`v0.3.13`), `/etc/litestream.yml`, and `/app/entrypoint.sh`:
  - **Local / VPS Modes (`LITESTREAM_GCS_BUCKET` unset):** Entrypoint runs `exec /app/server` directly against `<DATA_DIR>/site.db`. `docker-compose.yml` provides `COMPOSE_PROFILES` for `local` (host directory bind-mount), `volume` (named Docker volume), and `cloudrun` (local ephemeral `tmpfs` + GCS Litestream emulation).
  - **Serverless Google Cloud Run + Litestream Mode (`LITESTREAM_GCS_BUCKET` set):** Entrypoint restores `site.db` from `gs://$LITESTREAM_GCS_BUCKET/$LITESTREAM_GCS_PATH` on cold start (`-if-db-not-exists -if-replica-exists`) and runs `exec litestream replicate -exec "/app/server"` (pinned to `maxScale: 1`, `gen2`, `512Mi` RAM, `startup-cpu-boost`; declarative manifest in `deploy/cloudrun-service.yaml`).
- **Configuration (Env Vars):**
  - `PORT` (default `8080`)
  - `DATA_DIR` (default `./data` locally, `/data` in container)
  - `ADMIN_USER`, `ADMIN_PASSWORD_HASH`
  - `ENV` (`development` | `production` — controls `Secure` cookie flag and dev conveniences)
  - `TRUST_PROXY` (`true` | `false`, default `false` — controls whether `X-Forwarded-For` / `X-Real-IP` / `X-Forwarded-Proto` are trusted)
  - `LITESTREAM_GCS_BUCKET` (optional — enables Litestream restore/replicate against Google Cloud Storage when set)
  - `LITESTREAM_GCS_PATH` (optional, default `site.db` — object prefix inside `LITESTREAM_GCS_BUCKET`)
  - `COMPOSE_PROFILES` (Docker Compose CLI variable: `local`, `volume`, or `cloudrun`)
- **SEO, Security & Metadata:** Dynamic `<title>` (including HTMX partial tab title sync), meta description, Open Graph tags, branded 404 page, strict `Content-Security-Policy` (`script-src 'self'`), versioned static asset caching, `robots.txt`, and `sitemap.xml` generated from published projects.
