---
name: templ-component
description: >-
  Workflow for creating or updating a templ page/component and wiring it to an
  HTTP handler with HTMX partial support. Use when adding new UI sections,
  pages, or interactive HTMX fragments.
---

# Creating or Updating a `templ` Component

Follow these steps whenever adding or modifying a view or HTMX fragment.

## Steps

1. **Check the Spec**
   - Review [SPEC.md](../../../SPEC.md) for content, layout, styling, and interaction requirements.

2. **Define the View Model (if needed)**
   - Add or update typed Go structs in the appropriate `internal/` package so the template stays free of data-loading logic.

3. **Write the `.templ` Component**
   - Create or edit the `.templ` file in `internal/view/`.
   - If the view supports both full-page loads and HTMX partial swaps, structure it as:
     - A fragment component (e.g., `ProjectsSection(items []Project)`)
     - A page wrapper using the shared base layout (e.g., `ProjectsPage(items []Project)`)

4. **Wire the HTTP Handler**
   - In `internal/handler/`, inspect `r.Header.Get("HX-Request") == "true"`:
     - If HTMX partial request: render the fragment component.
     - Otherwise: render the full-page component.
   - Register the route in the HTTP mux.

5. **Generate & Verify**
   - Run `templ generate` to produce/update `*_templ.go`.
   - Run `go vet ./...` and `go test ./...`.
   - Add or update handler tests verifying both normal requests (full layout) and `HX-Request: true` requests (fragment only).
