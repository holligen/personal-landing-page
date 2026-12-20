---
description: Conventions for writing idiomatic Go and a-h/templ templates in this repository.
---

# Go & `a-h/templ` Guidelines

## Template Generation

- **Never edit `*_templ.go` files directly.** They are generated output.
- Always run `templ generate` after modifying any `.templ` file and before running `go test` or `go build`.
- Ensure generated `*_templ.go` files are never left out of sync with their `.templ` sources.

## Separation of Concerns

- Keep `.templ` files focused on presentation and markup.
- Do not perform I/O, database queries, or heavy data transformations inside `.templ` templates; prepare strongly typed view models in Go handlers/services and pass them into components.
- Prefer small, composable `templ` components (`Layout`, `Nav`, `Hero`, `Card`, etc.) over monolithic page templates.

## Rendering & HTTP Handlers

- Use Go's standard `net/http` patterns (`http.ServeMux` with method+path routing in Go 1.22+).
- Render components with `component.Render(r.Context(), w)` (or `templ.Handler(...)` for static components).
- Set `Content-Type: text/html; charset=utf-8` and appropriate HTTP status codes explicitly when rendering errors or custom responses.
- Always check and handle errors returned by `component.Render`.

## Safety & Formatting

- Rely on `templ`'s automatic HTML/attribute escaping; avoid `templ.Raw` unless rendering explicitly sanitized/trusted content (such as pre-rendered local Markdown).
- Run `templ fmt .` and `gofmt` to keep formatting consistent.
