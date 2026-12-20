---
name: verify-site
description: >-
  Run the full verification pipeline for the Go + templ + HTMX website:
  regenerate templ files, format, vet, test, and build. Use before finishing
  any code change or PR.
---

# Verify Site

Run this checklist after making changes to Go, `templ`, or static assets.

## Steps

1. **Regenerate Templates**
   ```bash
   templ generate
   ```
   Confirm the command succeeds with no syntax or type errors in `.templ` files.

2. **Format Check**
   ```bash
   templ fmt .
   gofmt -w .
   ```

3. **Static Analysis & Tests**
   ```bash
   go vet ./...
   go test -race ./...
   ```

4. **Build Verification**
   ```bash
   go build ./...
   ```

5. **Sanity Check**
   - Confirm no `*_templ.go` files were edited manually and all generated files match their `.templ` sources.
   - If the change affects UI or HTMX interactions, start the local server and verify both full-page loads and HTMX partial transitions.
