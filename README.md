# Personal Landing Page & Portfolio CMS

A single-binary personal website and lightweight content management system built with **Go**, **[`a-h/templ`](https://templ.guide/)**, **[HTMX](https://htmx.org/)**, **vanilla CSS**, and **pure-Go SQLite** (`modernc.org/sqlite`).

Designed with an editorial + technical aesthetic, the site compiles templates and static assets directly into one zero-CGO executable—requiring no Node.js toolchain, no external database server, and no client-side SPA framework.

See example: **[My Website](https://www.noahholliger.dev)**

**Notice:** This repo contains agentically developed code (models Gemini Neon and Gemini Carbon with Antigravity harness)

---

## Features

- **Public Showcase (`/`) — Configurable & Reorderable Sections**
  - **Hero:** Portrait frame, availability pill, positioning statement, social links, and optional **Resume (PDF)** download button.
  - **Quantitative Impact Strip:** High-signal metrics bar.
  - **About & Values:** Markdown-rendered personal narrative and core engineering principles.
  - **Career Timeline:** Structured Work Experience and Education entries with Markdown highlights.
  - **Technical Capabilities & Credentials:** Categorized skill matrix alongside certifications and degrees (e.g., GCP/AWS/etc certifications).
  - **Projects & Case Studies (`/projects/{slug}`):** Filterable project grid (`All`, `Featured`, and technology tags) with dedicated Markdown case-study pages.
  - **Field Leadership, Conferences & Training:** On-site customer consultations, conference representation, and workshops.
  - **Writing, Research & Field Notes (`/writing/{slug}`):** Articles, Master's thesis summary, and technical field notes with dedicated detail views.
  - **Endorsements:** Colleague and stakeholder testimonials (hidden by default until toggled visible in `/admin/sections`).
  - **Custom Markdown Sections:** Add arbitrary custom sections with auto-generated navbar links and numbered kickers.
  - **Contact Form (`POST /contact`):** Server-validated inquiry form with honeypot spam filtering and per-IP rate limiting, persisted directly to SQLite.
  - **Light & Dark Theme:** Light-first CSS custom-property design system that respects `prefers-color-scheme` with an instant manual toggle.
- **Built-in `/admin` CMS (`Inbox` · `Page Sections` · `Profile`)**
  - **Page Sections Hub (`/admin/sections`):** Click-and-drag rows by the handle (`⠿`) to reorder both the landing page and the auto-generated top navigation bar, toggle section visibility or navbar inclusion in one click, create custom Markdown sections, and jump directly into every section's content manager (`Projects`, `Writing`, `Career Timeline`, `Impact Metrics`, `Capabilities & Credentials`, `Field & Speaking`, and `Endorsements`)—all featuring consistent click-and-drag ordering.
  - **Contact Inbox (`/admin/messages`):** Filter inquiries (`All`, `Unread`, `Read`, `Archived`), toggle read/archive state, and delete messages with live HTMX badge updates.
  - **Profile Editor (`/admin/profile`):** Update name, tagline, location, availability, bio, click-and-drag reorderable Core Values and Social Links, portrait photo, and downloadable resume PDF (`/resume.pdf`) without rebuilding or redeploying.
- **Operational & Security Defaults**
  - Embedded SQL migrations applied automatically on startup + first-boot seed data.
  - Argon2id-verified admin login, SHA-256 hashed SQLite sessions (`HttpOnly`, `SameSite=Lax`), CSRF protection, strict `Content-Security-Policy` (`script-src 'self'`), MIME-validated uploads, and automatic cleanup of replaced/deleted files.
  - Built-in `GET /healthz`, `/robots.txt`, and dynamic `/sitemap.xml`.

---

## Quick Start (Local)

### Prerequisites

- **Go `1.27+`** (`templ` is pinned in `go.mod` as a Go tool—no separate global install required).

### Run Locally

```bash
# Build and start the server
go build -o bin/server ./cmd/server
./bin/server
```

On first startup, the server creates `./data/site.db`, runs all database migrations (including storing uploaded images and PDFs directly in SQLite), and seeds initial content.

- **Public Website:** http://localhost:8080
- **Admin CMS:** http://localhost:8080/admin

> **Development Login:** When `ENV=development` (the default) and `ADMIN_PASSWORD_HASH` is unset, the server enables temporary local credentials (`admin` / `admin`) and logs a warning. In `ENV=production`, `/admin` login is disabled until `ADMIN_PASSWORD_HASH` is configured.

---

## Using the `/admin` CMS

1. **Page Sections Hub & Click-and-Drag Ordering (`/admin/sections`)**
   - The top admin navigation stays focused on **Inbox**, **Page Sections**, and **Profile**—every section's content manager is accessed directly from its row in **Page Sections**.
   - **Click and drag** any row by its `⠿` handle (or use the `↑` / `↓` buttons) across **Page Sections**, **Projects**, **Career Timeline**, **Writing**, **Impact Metrics**, **Capabilities & Credentials**, **Field & Speaking**, **Endorsements**, and **Profile Values / Social Links**.
   - Click **Hide / Show** or **Nav: On / Nav: Off** on `/admin/sections` to toggle visibility on the page or in the top navbar instantaneously via HTMX, or click **+ New Custom Section** to add custom Markdown sections anywhere on the page.
2. **Profile, Portrait & Resume (`/admin/profile`)**
   - Edit your headline, location, availability badge, hero intro, and Markdown bio.
   - Add, edit, remove, and click-and-drag **Core Values** and **Social Links** (`https://`, `http://`, and `mailto:`).
   - Upload a **Portrait Photo** (JPEG, PNG, or WebP up to 5 MB) and/or a **Resume PDF** (up to 5 MB). Once a resume PDF is uploaded, `/resume.pdf` goes live and **Resume** buttons appear automatically in the site navigation and hero.
3. **Section Content Managers (accessed from `/admin/sections`)**
   - Manage **Projects** (`/admin/projects`), **Writing** (`/admin/writing`), **Career Timeline** (`/admin/experience`), **Impact Metrics** (`/admin/impact`), **Capabilities & Credentials** (`/admin/skills`), **Field & Speaking** (`/admin/speaking`), and **Endorsements** (`/admin/testimonials`) with full add/edit/delete forms and click-and-drag ordering.
4. **Contact Inbox (`/admin/messages`)**
   - Review messages submitted through the public contact form, reply directly via the sender's `mailto:` link, and organize submissions across **Unread**, **Read**, and **Archived** views.

---

## Configuration

Configure the server using environment variables (see [`.env.example`](./.env.example)):

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | HTTP listen port. |
| `DATA_DIR` | `./data` | Directory storing `site.db` (holds all content, sessions, and uploaded image/PDF BLOBs). |
| `ENV` | `development` | `development` or `production`. Enables `Secure` session cookies and requires `ADMIN_PASSWORD_HASH` in `production`. |
| `ADMIN_USER` | `admin` | Username for `/admin/login`. |
| `ADMIN_PASSWORD_HASH` | *(empty)* | PHC-encoded Argon2id hash of your admin password (required in `production`). |
| `TRUST_PROXY` | `false` | Set to `true` **only** when running behind a reverse proxy (e.g., Cloud Run, Caddy, Nginx, Fly.io, Cloudflare) that overwrites `X-Forwarded-For` and `X-Forwarded-Proto`. |
| `LITESTREAM_GCS_BUCKET` | *(empty)* | Optional. When set, [`scripts/entrypoint.sh`](./scripts/entrypoint.sh) automatically restores `site.db` from Google Cloud Storage on boot and streams WAL changes via Litestream. Forced empty in the `local` and `volume` Compose profiles. |
| `LITESTREAM_GCS_PATH` | `site.db` | Optional object path prefix inside `LITESTREAM_GCS_BUCKET`. |
| `COMPOSE_PROFILES` | `local` | Selects which service profile [`docker-compose.yml`](./docker-compose.yml) runs (`local`, `volume`, or `cloudrun`). |

### Generating an Admin Password Hash

Use the built-in CLI flag on the server binary to generate an Argon2id hash for `ADMIN_PASSWORD_HASH`:

```bash
./bin/server -hash-password "your-strong-password-here"
```

> **Tip:** Argon2id PHC hashes contain `$` characters (e.g., `$argon2id$v=19$m=65536,t=3,p=2$...`). Wrap the value in **single quotes** in shell scripts or `.env` files (`ADMIN_PASSWORD_HASH='$argon2id$...'`), or escape `$` as `$$` in `docker-compose.yml` so your shell or Compose does not expand variables inside the hash.

---

## Production Deployment (Docker)

The included [`Dockerfile`](./Dockerfile) and [`docker-compose.yml`](./docker-compose.yml) build a minimal, static, non-root Alpine container image with `CGO_ENABLED=0` and a health check against `GET /healthz`.

> **Security Note:** `.env` is excluded via [`.dockerignore`](./.dockerignore) so secrets like `ADMIN_PASSWORD_HASH` are never baked into image layers. Instead, `.env` is injected at **container runtime** via Docker Compose (`env_file`) or `docker run --env-file .env`.

### Option A: Docker Compose Profiles (Recommended — uses `.env` automatically)

[`docker-compose.yml`](./docker-compose.yml) defines three mutually exclusive profiles controlled by `COMPOSE_PROFILES` in `.env` (defaults to `local`):

- **`local`** *(default)* — Bind-mounts `${DATA_DIR:-./data}` from your host directory to `/data` (running as `1000:1000`) and forces Litestream off.
- **`volume`** — Uses an isolated Docker-managed named volume (`landing_page_data:/data`, running as `appuser` `10001`) and forces Litestream off.
- **`cloudrun`** — Locally emulates Google Cloud Run using an ephemeral in-memory `tmpfs` `/data` directory and live Litestream GCS replication via `~/.config/gcloud/application_default_credentials.json`.

1. Copy [`.env.example`](./.env.example) to `.env` and configure your credentials (`go run ./cmd/server -hash-password 'your-password'`).
   - *Note:* Wrap `ADMIN_PASSWORD_HASH` in single quotes inside `.env` (e.g., `ADMIN_PASSWORD_HASH='$argon2id$v=19$...'`) so `$` characters are not expanded by Docker Compose or your shell.
2. Start the default profile (`local`), or switch profiles anytime:

```bash
# Run default profile from .env (COMPOSE_PROFILES=local):
docker compose up -d --build

# Switch to isolated Docker named volume:
docker compose down && COMPOSE_PROFILES=volume docker compose up -d

# Locally emulate Cloud Run (ephemeral RAM /data + live GCS Litestream):
gcloud auth application-default login
docker compose down && COMPOSE_PROFILES=cloudrun docker compose up -d
```

### Option B: Standalone `docker run --env-file .env`

```bash
# 1. Build the image
docker build -t personal-landing-page:latest .

# 2. Run passing your .env file + persistent volume
docker run -d \
  --name landing-page \
  --restart unless-stopped \
  --env-file .env \
  -e DATA_DIR=/data \
  -p 8082:8082 \
  -v landing_page_data:/data \
  personal-landing-page:latest
```
*(Match `-p <PORT>:<PORT>` to the `PORT` set in your `.env`, and keep `-e DATA_DIR=/data` after `--env-file .env` so SQLite writes to the `/data` volume instead of `./data`.)*

### Option C: Serverless Google Cloud Run + Litestream (GCS)

Because all content, sessions, and uploaded images/PDFs live inside `site.db`, the same Docker image runs serverlessly on **Google Cloud Run** with continuous **[Litestream](https://litestream.io/)** replication to a private Cloud Storage bucket (see [`etc/litestream.yml`](./etc/litestream.yml), [`scripts/entrypoint.sh`](./scripts/entrypoint.sh), and [`deploy/cloudrun-service.yaml`](./deploy/cloudrun-service.yaml)).

- **Single-writer safety:** Always set `--max-instances=1` (with `--concurrency=80`) so two containers never write competing SQLite WAL streams simultaneously.
- **Scale-to-zero lifecycle:** On cold start, `entrypoint.sh` restores `/data/site.db` from GCS (`-if-db-not-exists -if-replica-exists`); during runtime, Litestream streams WAL frames every `1s`; on scale-down (`SIGTERM`), Litestream cleanly shuts down `/app/server` and performs a final synchronous WAL flush to GCS before exit.

```bash
export PROJECT_ID="your-gcp-project-id"
export REGION="us-central1"
export BUCKET="${PROJECT_ID}-landing-litestream"
export SA_NAME="landing-page-sa"
export SA_EMAIL="${SA_NAME}@${PROJECT_ID}.iam.gserviceaccount.com"

# 1. Create a private GCS bucket for Litestream replicas
gcloud storage buckets create "gs://${BUCKET}" \
  --project="${PROJECT_ID}" \
  --location="${REGION}" \
  --uniform-bucket-level-access

# 2. Create a least-privilege service account scoped strictly to that bucket
gcloud iam service-accounts create "${SA_NAME}" --project="${PROJECT_ID}"
gcloud storage buckets add-iam-policy-binding "gs://${BUCKET}" \
  --member="serviceAccount:${SA_EMAIL}" \
  --role="roles/storage.objectAdmin"

# 3. Store your Argon2id password hash in Secret Manager (avoids $ shell-escaping issues)
./bin/server -hash-password 'your-strong-password' | tr -d '\n' | \
  gcloud secrets create landing-admin-password-hash \
    --project="${PROJECT_ID}" \
    --data-file=-
gcloud secrets add-iam-policy-binding landing-admin-password-hash \
  --project="${PROJECT_ID}" \
  --member="serviceAccount:${SA_EMAIL}" \
  --role="roles/secretmanager.secretAccessor"

# 4. Build & push container image to Artifact Registry
gcloud artifacts repositories create containers \
  --project="${PROJECT_ID}" \
  --repository-format=docker \
  --location="${REGION}"
gcloud builds submit \
  --project="${PROJECT_ID}" \
  --tag "${REGION}-docker.pkg.dev/${PROJECT_ID}/containers/personal-landing-page:latest"

# 5. Deploy to Cloud Run (Gen2, 512Mi RAM for tmpfs SQLite, max-instances=1)
gcloud run deploy personal-landing-page \
  --project="${PROJECT_ID}" \
  --region="${REGION}" \
  --image="${REGION}-docker.pkg.dev/${PROJECT_ID}/containers/personal-landing-page:latest" \
  --service-account="${SA_EMAIL}" \
  --execution-environment=gen2 \
  --cpu-boost \
  --min-instances=0 \
  --max-instances=1 \
  --concurrency=80 \
  --memory=512Mi \
  --allow-unauthenticated \
  --set-env-vars="ENV=production,TRUST_PROXY=true,DATA_DIR=/data,ADMIN_USER=admin,LITESTREAM_GCS_BUCKET=${BUCKET},LITESTREAM_GCS_PATH=site.db" \
  --set-secrets="ADMIN_PASSWORD_HASH=landing-admin-password-hash:latest"
```

### Backing Up Your Data

All stateful data—including uploaded portrait photos, project cover images, and `/resume.pdf`—lives inside the single SQLite database (`<DATA_DIR>/site.db`), making backups and future Litestream replication completely self-contained:

```bash
sqlite3 data/site.db ".backup 'backup-site.db'"
```

---

## Development Guide

### Common Commands

```bash
# Regenerate Go code after editing any .templ file
go tool templ generate

# Format templates and Go source files
go tool templ fmt .
gofmt -w .

# Run static analysis and race-detector test suite
go vet ./...
go test -race ./...

# Build binary
go build -o bin/server ./cmd/server
```

> **Note:** Never edit `*_templ.go` files directly—they are generated from `.templ` sources by `go tool templ generate`.

### Project Structure

```text
├── cmd/server/          # Application entrypoint, .env loader, CLI flags, graceful shutdown
├── deploy/              # Declarative Google Cloud Run service manifest
├── etc/                 # Litestream GCS replication config (active when LITESTREAM_GCS_BUCKET is set)
├── internal/
│   ├── auth/            # Argon2id auth, SQLite sessions, CSRF middleware, rate limiter
│   ├── db/              # SQLite connection, WAL pragmas, embedded SQL migrations & seed
│   ├── handler/         # Public, SEO, healthcheck, and /admin HTTP handlers + tests
│   ├── markdown/        # Zero-dependency XSS-safe Markdown renderer
│   ├── store/           # Typed SQLite repository layer (content, sections, BLOB uploads)
│   ├── upload/          # MIME-sniffed image & PDF validation for SQLite BLOB storage
│   └── view/            # a-h/templ layouts, pages, and HTMX partial components
├── scripts/             # Dual-mode Docker entrypoint (direct local server vs. Litestream wrapper)
├── static/              # Embedded CSS design system, theme/sortable scripts, vendored HTMX
├── Dockerfile           # Multi-stage zero-CGO container build (Go + Litestream)
├── docker-compose.yml   # Docker Compose profiles: local bind-mount, named volume, & Cloud Run emulation
└── SPEC.md              # Architectural specification
```
