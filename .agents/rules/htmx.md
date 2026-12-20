---
description: Conventions for HTMX interactivity, partial rendering, and progressive enhancement.
---

# HTMX Guidelines

## Progressive Enhancement

- Every primary page route must return a complete HTML document (wrapped in the base layout) on a normal browser request.
- Detect HTMX requests via the `HX-Request: true` request header (and check `HX-Boosted` when relevant).
- When `HX-Request: true` is present, return only the targeted HTML partial/fragment rather than the full layout.
- Use `hx-push-url="true"` on navigation or filter transitions that represent bookmarkable views so the browser URL and back/forward history stay accurate.

## Markup & Targeting

- Keep HTMX attributes explicit and readable (`hx-get`, `hx-post`, `hx-target`, `hx-swap`).
- Prefer swapping well-defined semantic containers (`<main id="content">`, section wrappers, modal roots) over fragile CSS selectors.
- Use `hx-swap-oob="true"` sparingly and only when updating a secondary region (e.g., active nav state, toast notification, or page title) alongside the main swap.

## Forms, Validation & Feedback

- Return server-rendered HTML validation errors inline (with appropriate status handling or `hx-swap` targeting) rather than JSON error blobs.
- Include accessible loading and focus states (`hx-indicator`, `aria-live="polite"`, `aria-busy`) for interactive transitions.
- Avoid adding ad-hoc client-side JavaScript when HTMX or standard HTML/CSS can solve the interaction cleanly.
