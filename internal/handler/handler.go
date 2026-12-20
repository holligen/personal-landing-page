package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/holligen/personal-landing-page/internal/auth"
	"github.com/holligen/personal-landing-page/internal/store"
	"github.com/holligen/personal-landing-page/internal/upload"
	"github.com/holligen/personal-landing-page/internal/view"
	"github.com/holligen/personal-landing-page/static"
)

const maxPublicFormBytes = 64 << 10 // 64 KB cap for login and contact forms

type Handler struct {
	store          *store.Store
	auth           *auth.Manager
	trustProxy     bool
	contactLimiter *auth.RateLimiter
	loginLimiter   *auth.RateLimiter
}

func New(st *store.Store, authMgr *auth.Manager) *Handler {
	return &Handler{
		store:          st,
		auth:           authMgr,
		contactLimiter: auth.NewRateLimiter(5, 10*time.Minute),
		loginLimiter:   auth.NewRateLimiter(10, 15*time.Minute),
	}
}

func (h *Handler) SetTrustProxy(trust bool) {
	h.trustProxy = trust
}

// Prune cleans up expired SQLite sessions and idle rate-limiter keys.
func (h *Handler) Prune(ctx context.Context) {
	if err := h.store.PruneExpiredSessions(ctx); err != nil {
		slog.Warn("prune expired sessions", "err", err)
	}
	h.contactLimiter.Prune()
	h.loginLimiter.Prune()
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	// Static & uploaded assets
	staticServer := http.StripPrefix("/static/", http.FileServerFS(static.Assets))
	mux.Handle("GET /static/", staticCacheHeaders(staticServer))
	mux.HandleFunc("GET /uploads/{filename}", h.handleUploadServe)
	mux.HandleFunc("GET /resume.pdf", h.handleResumeServe)

	// Health & SEO
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /robots.txt", h.handleRobots)
	mux.HandleFunc("GET /sitemap.xml", h.handleSitemap)

	// Public pages & HTMX fragments
	mux.HandleFunc("GET /{$}", h.handleHome)
	mux.HandleFunc("GET /projects", h.handleProjectsFilter)
	mux.HandleFunc("GET /projects/{slug}", h.handleProjectDetail)
	mux.HandleFunc("GET /writing/{slug}", h.handleWritingDetail)
	mux.HandleFunc("POST /contact", h.handleContactSubmit)

	// Admin auth
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /admin/login", h.handleAdminLoginGet)
	mux.HandleFunc("POST /admin/login", h.handleAdminLoginPost)

	// Protected admin CMS routes
	adminMux := http.NewServeMux()
	adminMux.HandleFunc("POST /admin/logout", h.handleAdminLogout)

	// Inbox
	adminMux.HandleFunc("GET /admin/messages", h.handleAdminMessages)
	adminMux.HandleFunc("POST /admin/messages/{id}/status", h.handleAdminMessageStatus)
	adminMux.HandleFunc("DELETE /admin/messages/{id}", h.handleAdminMessageDelete)

	// Page Sections Builder (click-and-drag ordering, show/hide, custom sections)
	adminMux.HandleFunc("GET /admin/sections", h.handleAdminSections)
	adminMux.HandleFunc("POST /admin/sections/reorder", h.handleAdminSectionsReorder)
	adminMux.HandleFunc("GET /admin/sections/new", h.handleAdminSectionNew)
	adminMux.HandleFunc("POST /admin/sections", h.handleAdminSectionCreate)
	adminMux.HandleFunc("GET /admin/sections/{id}/edit", h.handleAdminSectionEdit)
	adminMux.HandleFunc("POST /admin/sections/{id}", h.handleAdminSectionUpdate)
	adminMux.HandleFunc("POST /admin/sections/{id}/toggle", h.handleAdminSectionToggle)
	adminMux.HandleFunc("POST /admin/sections/{id}/toggle-nav", h.handleAdminSectionToggleNav)
	adminMux.HandleFunc("DELETE /admin/sections/{id}", h.handleAdminSectionDelete)

	// Built-in Section Content Editors (all with click-and-drag ordering)
	adminMux.HandleFunc("GET /admin/impact", h.handleAdminImpact)
	adminMux.HandleFunc("POST /admin/impact/reorder", h.handleAdminImpactReorder)
	adminMux.HandleFunc("GET /admin/impact/new", h.handleAdminImpactNew)
	adminMux.HandleFunc("POST /admin/impact", h.handleAdminImpactCreate)
	adminMux.HandleFunc("GET /admin/impact/{id}/edit", h.handleAdminImpactEdit)
	adminMux.HandleFunc("POST /admin/impact/{id}", h.handleAdminImpactUpdate)
	adminMux.HandleFunc("DELETE /admin/impact/{id}", h.handleAdminImpactDelete)

	adminMux.HandleFunc("GET /admin/experience", h.handleAdminTimeline)
	adminMux.HandleFunc("POST /admin/experience/reorder", h.handleAdminTimelineReorder)
	adminMux.HandleFunc("GET /admin/experience/new", h.handleAdminTimelineNew)
	adminMux.HandleFunc("POST /admin/experience", h.handleAdminTimelineCreate)
	adminMux.HandleFunc("GET /admin/experience/{id}/edit", h.handleAdminTimelineEdit)
	adminMux.HandleFunc("POST /admin/experience/{id}", h.handleAdminTimelineUpdate)
	adminMux.HandleFunc("DELETE /admin/experience/{id}", h.handleAdminTimelineDelete)

	adminMux.HandleFunc("GET /admin/skills", h.handleAdminSkills)
	adminMux.HandleFunc("POST /admin/skills/groups/reorder", h.handleAdminSkillGroupsReorder)
	adminMux.HandleFunc("GET /admin/skills/groups/new", h.handleAdminSkillGroupNew)
	adminMux.HandleFunc("POST /admin/skills/groups", h.handleAdminSkillGroupCreate)
	adminMux.HandleFunc("GET /admin/skills/groups/{id}/edit", h.handleAdminSkillGroupEdit)
	adminMux.HandleFunc("POST /admin/skills/groups/{id}", h.handleAdminSkillGroupUpdate)
	adminMux.HandleFunc("DELETE /admin/skills/groups/{id}", h.handleAdminSkillGroupDelete)
	adminMux.HandleFunc("POST /admin/skills/credentials/reorder", h.handleAdminCredentialsReorder)
	adminMux.HandleFunc("GET /admin/skills/credentials/new", h.handleAdminCredentialNew)
	adminMux.HandleFunc("POST /admin/skills/credentials", h.handleAdminCredentialCreate)
	adminMux.HandleFunc("GET /admin/skills/credentials/{id}/edit", h.handleAdminCredentialEdit)
	adminMux.HandleFunc("POST /admin/skills/credentials/{id}", h.handleAdminCredentialUpdate)
	adminMux.HandleFunc("DELETE /admin/skills/credentials/{id}", h.handleAdminCredentialDelete)

	adminMux.HandleFunc("GET /admin/speaking", h.handleAdminSpeaking)
	adminMux.HandleFunc("POST /admin/speaking/reorder", h.handleAdminSpeakingReorder)
	adminMux.HandleFunc("GET /admin/speaking/new", h.handleAdminSpeakingNew)
	adminMux.HandleFunc("POST /admin/speaking", h.handleAdminSpeakingCreate)
	adminMux.HandleFunc("GET /admin/speaking/{id}/edit", h.handleAdminSpeakingEdit)
	adminMux.HandleFunc("POST /admin/speaking/{id}", h.handleAdminSpeakingUpdate)
	adminMux.HandleFunc("DELETE /admin/speaking/{id}", h.handleAdminSpeakingDelete)

	adminMux.HandleFunc("GET /admin/testimonials", h.handleAdminTestimonials)
	adminMux.HandleFunc("POST /admin/testimonials/reorder", h.handleAdminTestimonialsReorder)
	adminMux.HandleFunc("GET /admin/testimonials/new", h.handleAdminTestimonialNew)
	adminMux.HandleFunc("POST /admin/testimonials", h.handleAdminTestimonialCreate)
	adminMux.HandleFunc("GET /admin/testimonials/{id}/edit", h.handleAdminTestimonialEdit)
	adminMux.HandleFunc("POST /admin/testimonials/{id}", h.handleAdminTestimonialUpdate)
	adminMux.HandleFunc("DELETE /admin/testimonials/{id}", h.handleAdminTestimonialDelete)

	// Projects
	adminMux.HandleFunc("GET /admin/projects", h.handleAdminProjects)
	adminMux.HandleFunc("POST /admin/projects/reorder", h.handleAdminProjectsReorder)
	adminMux.HandleFunc("GET /admin/projects/new", h.handleAdminProjectNew)
	adminMux.HandleFunc("POST /admin/projects", h.handleAdminProjectCreate)
	adminMux.HandleFunc("GET /admin/projects/{id}/edit", h.handleAdminProjectEdit)
	adminMux.HandleFunc("POST /admin/projects/{id}", h.handleAdminProjectUpdate)
	adminMux.HandleFunc("POST /admin/projects/{id}/toggle-published", h.handleAdminProjectTogglePublished)
	adminMux.HandleFunc("POST /admin/projects/{id}/toggle-featured", h.handleAdminProjectToggleFeatured)
	adminMux.HandleFunc("DELETE /admin/projects/{id}", h.handleAdminProjectDelete)

	// Writing & Research
	adminMux.HandleFunc("GET /admin/writing", h.handleAdminWriting)
	adminMux.HandleFunc("POST /admin/writing/reorder", h.handleAdminWritingReorder)
	adminMux.HandleFunc("GET /admin/writing/new", h.handleAdminWritingNew)
	adminMux.HandleFunc("POST /admin/writing", h.handleAdminWritingCreate)
	adminMux.HandleFunc("GET /admin/writing/{id}/edit", h.handleAdminWritingEdit)
	adminMux.HandleFunc("POST /admin/writing/{id}", h.handleAdminWritingUpdate)
	adminMux.HandleFunc("POST /admin/writing/{id}/toggle-published", h.handleAdminWritingTogglePublished)
	adminMux.HandleFunc("DELETE /admin/writing/{id}", h.handleAdminWritingDelete)

	// Shared Markdown preview & Profile
	adminMux.HandleFunc("POST /admin/preview", h.handleAdminMarkdownPreview)
	adminMux.HandleFunc("GET /admin/profile", h.handleAdminProfileGet)
	adminMux.HandleFunc("POST /admin/profile", h.handleAdminProfilePost)

	protectedAdmin := h.auth.RequireAuth(h.auth.RequireCSRF(adminMux))
	mux.Handle("/admin/", protectedAdmin)

	// Catch-all branded 404 for unmatched GET routes
	mux.HandleFunc("/", h.handleNotFound)

	return securityHeaders(mux)
}

func (h *Handler) loadNavItems(ctx context.Context) []view.NavItem {
	sections, err := h.store.ListPageSections(ctx, true)
	if err != nil {
		return nil
	}
	return view.BuildNavItems(sections)
}

func (h *Handler) buildProjectsGridData(ctx context.Context, activeTag string, featuredOnly bool, sectionSlug string) (view.ProjectsGridData, error) {
	allPublished, err := h.store.ListProjects(ctx, true, "")
	if err != nil {
		return view.ProjectsGridData{}, err
	}
	tags, err := h.store.ListAllTags(ctx, true)
	if err != nil {
		return view.ProjectsGridData{}, err
	}

	featuredCount := 0
	for _, p := range allPublished {
		if p.Featured {
			featuredCount++
		}
	}

	var filtered []store.Project
	if activeTag != "" {
		filtered, err = h.store.ListProjects(ctx, true, activeTag)
		if err != nil {
			return view.ProjectsGridData{}, err
		}
	} else if featuredOnly {
		for _, p := range allPublished {
			if p.Featured {
				filtered = append(filtered, p)
			}
		}
	} else {
		filtered = allPublished
	}

	return view.ProjectsGridData{
		Projects:      filtered,
		Tags:          tags,
		ActiveTag:     activeTag,
		FeaturedOnly:  featuredOnly && activeTag == "",
		TotalCount:    len(allPublished),
		FeaturedCount: featuredCount,
		SectionSlug:   sectionSlug,
	}, nil
}

func (h *Handler) buildHomeViewData(ctx context.Context, activeTag string, featuredOnly bool, contact view.ContactFormState) (view.HomeViewData, error) {
	profile, err := h.store.GetProfile(ctx)
	if err != nil {
		return view.HomeViewData{}, err
	}
	sections, err := h.store.ListPageSections(ctx, true)
	if err != nil {
		return view.HomeViewData{}, err
	}

	var projectsSlug, contactSlug string
	enabledKinds := make(map[string]bool, len(sections))
	for _, s := range sections {
		enabledKinds[s.Kind] = true
		if s.Kind == "projects" {
			projectsSlug = s.Slug
		}
		if s.Kind == "contact" {
			contactSlug = s.Slug
		}
	}

	data := view.HomeViewData{
		Profile:      profile,
		NavItems:     view.BuildNavItems(sections),
		Sections:     view.BuildRenderableSections(sections),
		Contact:      contact,
		ProjectsSlug: projectsSlug,
		ContactSlug:  contactSlug,
	}

	if enabledKinds["impact"] {
		data.ImpactMetrics, _ = h.store.ListImpactMetrics(ctx)
	}
	if enabledKinds["experience"] {
		data.Timeline, _ = h.store.ListTimelineItems(ctx)
	}
	if enabledKinds["skills"] {
		data.SkillGroups, _ = h.store.ListSkillGroups(ctx)
		data.Credentials, _ = h.store.ListCredentials(ctx)
	}
	if enabledKinds["projects"] {
		grid, err := h.buildProjectsGridData(ctx, activeTag, featuredOnly, projectsSlug)
		if err != nil {
			return view.HomeViewData{}, err
		}
		data.Grid = grid
	}
	if enabledKinds["writing"] {
		data.WritingPosts, _ = h.store.ListWritingPosts(ctx, true)
	}
	if enabledKinds["speaking"] {
		data.SpeakingItems, _ = h.store.ListSpeakingItems(ctx)
	}
	if enabledKinds["testimonials"] {
		data.Testimonials, _ = h.store.ListTestimonials(ctx)
	}

	return data, nil
}

func (h *Handler) handleHome(w http.ResponseWriter, r *http.Request) {
	activeTag := strings.TrimSpace(r.URL.Query().Get("tag"))
	featuredOnly := r.URL.Query().Get("featured") == "1"

	data, err := h.buildHomeViewData(r.Context(), activeTag, featuredOnly, view.ContactFormState{})
	if err != nil {
		slog.Error("load home data", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if isHTMX(r) {
		render(w, r, http.StatusOK, view.HomePartial(data))
		return
	}
	render(w, r, http.StatusOK, view.HomePage(data))
}

func (h *Handler) handleProjectsFilter(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	activeTag := strings.TrimSpace(r.URL.Query().Get("tag"))
	featuredOnly := r.URL.Query().Get("featured") == "1"

	if !isHTMX(r) {
		target := "/#projects"
		if activeTag != "" {
			target = "/?tag=" + url.QueryEscape(activeTag) + "#projects"
		} else if featuredOnly {
			target = "/?featured=1#projects"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}

	grid, err := h.buildProjectsGridData(ctx, activeTag, featuredOnly, "projects")
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.ProjectsGrid(grid))
}

func (h *Handler) handleProjectDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	slug := r.PathValue("slug")

	project, err := h.store.GetProjectBySlug(ctx, slug, true)
	if errors.Is(err, store.ErrNotFound) {
		h.handleNotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("get project", "slug", slug, "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	profile, err := h.store.GetProfile(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if isHTMX(r) {
		render(w, r, http.StatusOK, view.ProjectPartial(profile, project))
		return
	}
	render(w, r, http.StatusOK, view.ProjectPage(profile, h.loadNavItems(ctx), project))
}

func (h *Handler) handleWritingDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	slug := r.PathValue("slug")

	post, err := h.store.GetWritingPostBySlug(ctx, slug, true)
	if errors.Is(err, store.ErrNotFound) {
		h.handleNotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("get writing post", "slug", slug, "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	profile, err := h.store.GetProfile(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if isHTMX(r) {
		render(w, r, http.StatusOK, view.WritingPartial(profile, post))
		return
	}
	render(w, r, http.StatusOK, view.WritingPage(profile, h.loadNavItems(ctx), post))
}

func (h *Handler) handleContactSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPublicFormBytes)
	if err := r.ParseForm(); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	// Honeypot check: silently pretend success to bots.
	if strings.TrimSpace(r.FormValue("website")) != "" {
		h.renderContactResponse(w, r, http.StatusOK, view.ContactFormState{Success: true})
		return
	}

	ip := h.clientIP(r)
	if !h.contactLimiter.Allow(ip) {
		h.renderContactResponse(w, r, http.StatusTooManyRequests, view.ContactFormState{
			Name:    strings.TrimSpace(r.FormValue("name")),
			Email:   strings.TrimSpace(r.FormValue("email")),
			Subject: strings.TrimSpace(r.FormValue("subject")),
			Message: strings.TrimSpace(r.FormValue("message")),
			Error:   "Too many submissions right now. Please try again in a few minutes.",
		})
		return
	}

	state := view.ContactFormState{
		Name:    strings.TrimSpace(r.FormValue("name")),
		Email:   strings.TrimSpace(r.FormValue("email")),
		Subject: strings.TrimSpace(r.FormValue("subject")),
		Message: strings.TrimSpace(r.FormValue("message")),
	}

	if state.Name == "" || len(state.Name) > 120 {
		state.Error = "Please enter your name (max 120 characters)."
		h.renderContactResponse(w, r, http.StatusUnprocessableEntity, state)
		return
	}
	if _, err := mail.ParseAddress(state.Email); err != nil || len(state.Email) > 200 {
		state.Error = "Please enter a valid email address."
		h.renderContactResponse(w, r, http.StatusUnprocessableEntity, state)
		return
	}
	if len(state.Subject) > 200 {
		state.Error = "Subject must be 200 characters or fewer."
		h.renderContactResponse(w, r, http.StatusUnprocessableEntity, state)
		return
	}
	if state.Message == "" || len(state.Message) > 5000 {
		state.Error = "Please include a message (max 5,000 characters)."
		h.renderContactResponse(w, r, http.StatusUnprocessableEntity, state)
		return
	}

	ipSum := sha256.Sum256([]byte(ip))
	_, err := h.store.CreateContactMessage(r.Context(), store.ContactMessage{
		Name:    state.Name,
		Email:   state.Email,
		Subject: state.Subject,
		Message: state.Message,
		IPHash:  hex.EncodeToString(ipSum[:8]),
	})
	if err != nil {
		slog.Error("save contact message", "err", err)
		state.Error = "Could not save your message right now. Please try again."
		h.renderContactResponse(w, r, http.StatusInternalServerError, state)
		return
	}

	h.renderContactResponse(w, r, http.StatusOK, view.ContactFormState{Success: true})
}

func (h *Handler) renderContactResponse(w http.ResponseWriter, r *http.Request, status int, state view.ContactFormState) {
	if isHTMX(r) {
		if status == http.StatusUnprocessableEntity || status == http.StatusTooManyRequests {
			status = http.StatusOK
		}
		render(w, r, status, view.ContactForm(state))
		return
	}

	data, err := h.buildHomeViewData(r.Context(), "", false, state)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, status, view.HomePage(data))
}

func (h *Handler) handleUploadServe(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("filename")
	if !upload.ValidFilename(name) {
		h.handleNotFound(w, r)
		return
	}
	u, err := h.store.GetUpload(r.Context(), name)
	if err != nil {
		h.handleNotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", u.MIMEType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if u.SHA256 != "" {
		w.Header().Set("ETag", `"`+u.SHA256+`"`)
	}
	http.ServeContent(w, r, u.Filename, u.CreatedAt, bytes.NewReader(u.Data))
}

func (h *Handler) handleResumeServe(w http.ResponseWriter, r *http.Request) {
	profile, err := h.store.GetProfile(r.Context())
	if err != nil || !strings.HasPrefix(profile.ResumePath, "/uploads/") {
		h.handleNotFound(w, r)
		return
	}
	name := strings.TrimPrefix(profile.ResumePath, "/uploads/")
	if !upload.ValidFilename(name) {
		h.handleNotFound(w, r)
		return
	}
	u, err := h.store.GetUpload(r.Context(), name)
	if err != nil {
		h.handleNotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="resume.pdf"`)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if u.SHA256 != "" {
		w.Header().Set("ETag", `"`+u.SHA256+`"`)
	}
	http.ServeContent(w, r, "resume.pdf", u.CreatedAt, bytes.NewReader(u.Data))
}

func (h *Handler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Ping(r.Context()); err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"degraded"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (h *Handler) handleNotFound(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	profile, err := h.store.GetProfile(ctx)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if isHTMX(r) {
		render(w, r, http.StatusNotFound, view.NotFoundPartial(profile))
		return
	}
	render(w, r, http.StatusNotFound, view.NotFoundPage(profile, h.loadNavItems(ctx)))
}

func (h *Handler) handleRobots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("User-agent: *\nAllow: /\nDisallow: /admin/\n"))
}

func (h *Handler) handleSitemap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	projects, err := h.store.ListProjects(ctx, true, "")
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	posts, _ := h.store.ListWritingPosts(ctx, true)

	scheme := "https"
	if r.TLS == nil && (!h.trustProxy || r.Header.Get("X-Forwarded-Proto") != "https") {
		scheme = "http"
	}
	base := fmt.Sprintf("%s://%s", scheme, r.Host)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	b.WriteString(fmt.Sprintf("  <url><loc>%s/</loc></url>\n", base))
	for _, p := range projects {
		b.WriteString(fmt.Sprintf("  <url><loc>%s/projects/%s</loc></url>\n", base, p.Slug))
	}
	for _, wp := range posts {
		b.WriteString(fmt.Sprintf("  <url><loc>%s/writing/%s</loc></url>\n", base, wp.Slug))
	}
	b.WriteString("</urlset>\n")

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("render component", "path", r.URL.Path, "err", err)
	}
}

func (h *Handler) clientIP(r *http.Request) string {
	if h.trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first, _, ok := strings.Cut(xff, ","); ok {
				return strings.TrimSpace(first)
			}
			return strings.TrimSpace(xff)
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func staticCacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}
