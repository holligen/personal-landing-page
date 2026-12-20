---
description: Security, SQLite, authentication, upload handling, and Markdown sanitization rules.
---

# SQLite & Security Guidelines

## SQLite (`modernc.org/sqlite`)

- Configure SQLite on startup with WAL mode (`PRAGMA journal_mode=WAL`), foreign keys (`PRAGMA foreign_keys=ON`), and a reasonable busy timeout (`PRAGMA busy_timeout=5000`).
- Always use parameterized SQL queries (`?`); never interpolate user input into SQL strings.
- Store SQL schema migrations as embedded `.sql` files in `internal/db/migrations/` and run them idempotently on startup.
- Keep initial seed data idempotent so restarting with an existing database never overwrites admin edits.

## Admin Authentication & CSRF

- Protect all `/admin/*` routes (except `/admin/login`) with server-side session middleware.
- Store only hashed session tokens in SQLite (`sha256`); never store raw tokens in the database.
- Set session cookies with `HttpOnly: true`, `SameSite: http.SameSiteLaxMode`, `Path: "/admin"`, and `Secure: true` outside local development.
- Verify admin passwords against `ADMIN_PASSWORD_HASH` using constant-time PHC Argon2id verification (`golang.org/x/crypto/argon2`); never hardcode credentials.
- Enforce CSRF protection on all state-changing requests (`POST`, `PUT`, `PATCH`, `DELETE`) in `/admin`.

## Markdown & Uploads

- Always render Markdown through `internal/markdown.Render(...)`, which escapes all raw HTML and restricts link schemes to `http://`, `https://`, and `mailto:`, before passing output to `templ.Raw(...)`.
- For image and PDF uploads in `/admin`:
  - Enforce a strict maximum file size (`http.MaxBytesReader` + `upload.MaxUploadBytes`, e.g., 5 MB).
  - Detect content type from actual file bytes (`http.DetectContentType`) and allow only safe types (`image/jpeg`, `image/png`, `image/webp` for images; `application/pdf` for resume).
  - Generate random server-side filenames (hex + validated extension); never trust client-provided filenames or paths.
  - Persist uploaded bytes directly in the SQLite `uploads` BLOB table, delete orphaned BLOBs when replaced or removed, and validate flat filenames (`upload.ValidFilename`) when serving `/uploads/{filename}`.

## Public Contact Form

- Include a hidden honeypot field and per-IP rate limiting on `POST /contact` to reduce spam.
- Validate field lengths and email format server-side before inserting into SQLite.
