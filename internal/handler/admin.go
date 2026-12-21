package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/holligen/personal-landing-page/internal/auth"
	"github.com/holligen/personal-landing-page/internal/markdown"
	"github.com/holligen/personal-landing-page/internal/store"
	"github.com/holligen/personal-landing-page/internal/upload"
	"github.com/holligen/personal-landing-page/internal/view"
)

var slugSanitizeRe = regexp.MustCompile(`[^a-z0-9-]+`)

func (h *Handler) handleAdminLoginGet(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.auth.CurrentSession(r); ok {
		http.Redirect(w, r, "/admin/messages", http.StatusSeeOther)
		return
	}
	render(w, r, http.StatusOK, view.AdminLoginPage(""))
}

func (h *Handler) handleAdminLoginPost(w http.ResponseWriter, r *http.Request) {
	ip := h.clientIP(r)
	if !h.loginLimiter.Allow(ip) {
		render(w, r, http.StatusTooManyRequests, view.AdminLoginPage("Too many login attempts. Please wait before trying again."))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPublicFormBytes)
	if err := r.ParseForm(); err != nil {
		render(w, r, http.StatusBadRequest, view.AdminLoginPage("Invalid form submission."))
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	if err := h.auth.Login(r.Context(), w, username, password); err != nil {
		render(w, r, http.StatusUnauthorized, view.AdminLoginPage("Invalid username or password."))
		return
	}

	http.Redirect(w, r, "/admin/messages", http.StatusSeeOther)
}

func (h *Handler) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	h.auth.Logout(r.Context(), w, r)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// --- Messages ---

func normalizeMessageFilter(raw string) string {
	switch strings.TrimSpace(raw) {
	case "unread", "read", "archived":
		return strings.TrimSpace(raw)
	default:
		return "all"
	}
}

func (h *Handler) handleAdminMessages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	filter := normalizeMessageFilter(r.URL.Query().Get("status"))

	msgs, err := h.store.ListContactMessages(ctx, filter)
	if err != nil {
		slog.Error("list admin messages", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, err := h.store.GetContactMessageCounts(ctx)
	if err != nil {
		slog.Error("count admin messages", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if isHTMX(r) {
		render(w, r, http.StatusOK, view.AdminMessagesRegionWithNavOOB(msgs, counts, filter))
		return
	}

	render(w, r, http.StatusOK, view.AdminMessagesPage(view.AdminMessagesData{
		Messages:  msgs,
		Counts:    counts,
		Filter:    filter,
		CSRFToken: auth.CSRFToken(r),
	}))
}

func (h *Handler) renderUpdatedMessagesRegion(ctx context.Context, w http.ResponseWriter, r *http.Request, filter string) {
	filter = normalizeMessageFilter(filter)
	msgs, err := h.store.ListContactMessages(ctx, filter)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, err := h.store.GetContactMessageCounts(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminMessagesRegionWithNavOOB(msgs, counts, filter))
}

func (h *Handler) handleAdminMessageStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid message id", http.StatusBadRequest)
		return
	}
	status := r.URL.Query().Get("status")
	if status != "unread" && status != "read" && status != "archived" {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}

	_, err = h.store.UpdateContactMessageStatus(r.Context(), id, status)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if isHTMX(r) {
		h.renderUpdatedMessagesRegion(r.Context(), w, r, r.URL.Query().Get("filter"))
		return
	}
	http.Redirect(w, r, "/admin/messages", http.StatusSeeOther)
}

func (h *Handler) handleAdminMessageDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid message id", http.StatusBadRequest)
		return
	}
	if err := h.store.DeleteContactMessage(r.Context(), id); err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderUpdatedMessagesRegion(r.Context(), w, r, r.URL.Query().Get("filter"))
		return
	}
	http.Redirect(w, r, "/admin/messages", http.StatusSeeOther)
}

// --- Projects ---

func (h *Handler) handleAdminProjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	projects, err := h.store.ListProjects(ctx, false, "")
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminProjectsPage(view.AdminProjectsData{
		Projects:    projects,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminProjectNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminProjectFormPage(view.AdminProjectFormData{
		Project:     store.Project{Published: true},
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminProjectEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid project id", http.StatusBadRequest)
		return
	}
	project, err := h.store.GetProjectByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminProjectFormPage(view.AdminProjectFormData{
		Project:     project,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminProjectCreate(w http.ResponseWriter, r *http.Request) {
	h.saveProject(w, r, 0, true)
}

func (h *Handler) handleAdminProjectUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid project id", http.StatusBadRequest)
		return
	}
	h.saveProject(w, r, id, false)
}

func (h *Handler) saveProject(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	ctx := r.Context()
	if err := r.ParseMultipartForm(upload.MaxUploadBytes + (1 << 20)); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "upload exceeds maximum allowed size", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid form upload", http.StatusBadRequest)
		return
	}

	var existing store.Project
	if !isNew {
		var err error
		existing, err = h.store.GetProjectByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
	}

	p := store.Project{
		ID:             id,
		Title:          strings.TrimSpace(r.FormValue("title")),
		Slug:           cleanSlug(r.FormValue("slug")),
		Role:           strings.TrimSpace(r.FormValue("role")),
		Timeframe:      strings.TrimSpace(r.FormValue("timeframe")),
		Summary:        strings.TrimSpace(r.FormValue("summary")),
		BodyMD:         r.FormValue("body_md"),
		CoverImagePath: existing.CoverImagePath,
		Tags:           parseCommaList(r.FormValue("tags")),
		RepoURL:        strings.TrimSpace(r.FormValue("repo_url")),
		LiveURL:        strings.TrimSpace(r.FormValue("live_url")),
		Published:      r.FormValue("published") == "1",
		Featured:       r.FormValue("featured") == "1",
	}

	counts, _ := h.store.GetContactMessageCounts(ctx)
	renderErr := func(msg string) {
		render(w, r, http.StatusUnprocessableEntity, view.AdminProjectFormPage(view.AdminProjectFormData{
			Project:     p,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       msg,
		}))
	}

	if p.Title == "" || p.Slug == "" || p.Summary == "" {
		renderErr("Title, URL slug, and summary are required.")
		return
	}
	if p.RepoURL != "" && !isAllowedAdminURL(p.RepoURL, false) {
		renderErr("Repository URL must start with http:// or https://.")
		return
	}
	if p.LiveURL != "" && !isAllowedAdminURL(p.LiveURL, false) {
		renderErr("Live URL must start with http:// or https://.")
		return
	}

	oldCover := existing.CoverImagePath
	removeCover := r.FormValue("remove_cover") == "1"

	parsedImg, err := upload.ReadImage(r, "cover_image")
	if err != nil && !errors.Is(err, upload.ErrNoFile) {
		renderErr("Cover image error: " + err.Error())
		return
	}

	var imgPath string
	if parsedImg.Filename != "" {
		if err := h.persistUpload(ctx, parsedImg); err != nil {
			renderErr("Could not save cover image: " + err.Error())
			return
		}
		imgPath = parsedImg.PublicPath
		p.CoverImagePath = imgPath
	} else if removeCover {
		p.CoverImagePath = ""
	}

	if isNew {
		if _, err := h.store.CreateProject(ctx, p); err != nil {
			if imgPath != "" {
				_ = h.store.DeleteUploadByPath(ctx, imgPath)
			}
			renderErr("Could not create project (ensure slug is unique): " + err.Error())
			return
		}
	} else {
		if err := h.store.UpdateProject(ctx, p); err != nil {
			if imgPath != "" {
				_ = h.store.DeleteUploadByPath(ctx, imgPath)
			}
			renderErr("Could not update project: " + err.Error())
			return
		}
		if oldCover != "" && oldCover != p.CoverImagePath {
			_ = h.store.DeleteUploadByPath(ctx, oldCover)
		}
	}

	http.Redirect(w, r, "/admin/projects", http.StatusSeeOther)
}

func (h *Handler) renderProjectsListPartial(w http.ResponseWriter, r *http.Request) {
	projects, err := h.store.ListProjects(r.Context(), false, "")
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminProjectsList(projects))
}

func (h *Handler) handleAdminProjectsReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderProjects(r.Context(), ids); err != nil {
		http.Error(w, "failed to save project order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderProjectsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/projects", http.StatusSeeOther)
}

func (h *Handler) handleAdminProjectTogglePublished(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if _, err := h.store.ToggleProjectPublished(r.Context(), id); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	h.renderProjectsListPartial(w, r)
}

func (h *Handler) handleAdminProjectToggleFeatured(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if _, err := h.store.ToggleProjectFeatured(r.Context(), id); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	h.renderProjectsListPartial(w, r)
}

func (h *Handler) handleAdminProjectDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	existing, _ := h.store.GetProjectByID(r.Context(), id)
	if err := h.store.DeleteProject(r.Context(), id); err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if existing.CoverImagePath != "" {
		_ = h.store.DeleteUploadByPath(r.Context(), existing.CoverImagePath)
	}
	if isHTMX(r) {
		h.renderProjectsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/projects", http.StatusSeeOther)
}

func (h *Handler) handleAdminMarkdownPreview(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	src := r.FormValue("body_md")
	if src == "" {
		src = r.FormValue("highlights_md")
	}
	if src == "" {
		src = r.FormValue("bio_md")
	}
	htmlOut := markdown.Render(src)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(htmlOut))
}

// --- Profile ---

func (h *Handler) handleAdminProfileGet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := h.store.GetProfile(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminProfilePage(view.AdminProfileData{
		Profile:     p,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
		Saved:       r.URL.Query().Get("saved") == "1",
	}))
}

func (h *Handler) handleAdminProfilePost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseMultipartForm((upload.MaxUploadBytes * 2) + (1 << 20)); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "upload exceeds maximum allowed size", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid form upload", http.StatusBadRequest)
		return
	}

	existing, err := h.store.GetProfile(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	var values []store.ValueItem
	if titles := r.Form["value_title"]; len(titles) > 0 {
		descs := r.Form["value_desc"]
		for i, rawTitle := range titles {
			t := strings.TrimSpace(rawTitle)
			d := ""
			if i < len(descs) {
				d = strings.TrimSpace(descs[i])
			}
			if t == "" && d == "" {
				continue
			}
			values = append(values, store.ValueItem{Title: t, Description: d})
		}
	} else if rawVals := r.FormValue("values_text"); rawVals != "" {
		values = parseValuesText(rawVals)
	}

	var links []store.SocialLink
	var linkErr error
	if labels := r.Form["link_label"]; len(labels) > 0 {
		urls := r.Form["link_url"]
		for i, rawLabel := range labels {
			lbl := strings.TrimSpace(rawLabel)
			u := ""
			if i < len(urls) {
				u = strings.TrimSpace(urls[i])
			}
			if lbl == "" && u == "" {
				continue
			}
			if lbl == "" || u == "" {
				linkErr = fmt.Errorf("each social link requires both a label and URL")
				break
			}
			if !isAllowedAdminURL(u, true) {
				linkErr = fmt.Errorf("social link %q must start with http://, https://, or mailto:", lbl)
				break
			}
			links = append(links, store.SocialLink{Label: lbl, URL: u})
		}
	} else if rawLinks := r.FormValue("links_text"); rawLinks != "" {
		links, linkErr = parseLinksTextValidated(rawLinks)
	}

	updated := store.Profile{
		ID:           1,
		Name:         strings.TrimSpace(r.FormValue("name")),
		Tagline:      strings.TrimSpace(r.FormValue("tagline")),
		Location:     strings.TrimSpace(r.FormValue("location")),
		Availability: strings.TrimSpace(r.FormValue("availability")),
		HeroIntro:    strings.TrimSpace(r.FormValue("hero_intro")),
		BioMD:        r.FormValue("bio_md"),
		Values:       values,
		PortraitPath: existing.PortraitPath,
		ResumePath:   existing.ResumePath,
		Links:        links,
	}

	counts, _ := h.store.GetContactMessageCounts(ctx)
	renderErr := func(msg string) {
		render(w, r, http.StatusUnprocessableEntity, view.AdminProfilePage(view.AdminProfileData{
			Profile:     updated,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       msg,
		}))
	}

	if updated.Name == "" || updated.Tagline == "" || updated.HeroIntro == "" {
		renderErr("Name, tagline, and hero intro are required.")
		return
	}
	if linkErr != nil {
		renderErr(linkErr.Error())
		return
	}

	parsedPortrait, err := upload.ReadImage(r, "portrait")
	if err != nil && !errors.Is(err, upload.ErrNoFile) {
		renderErr("Portrait upload error: " + err.Error())
		return
	}

	parsedResume, err := upload.ReadPDF(r, "resume_pdf")
	if err != nil && !errors.Is(err, upload.ErrNoFile) {
		renderErr("Resume PDF upload error: " + err.Error())
		return
	}

	var portraitPath, resumePath string
	if parsedPortrait.Filename != "" {
		if err := h.persistUpload(ctx, parsedPortrait); err != nil {
			renderErr("Portrait save error: " + err.Error())
			return
		}
		portraitPath = parsedPortrait.PublicPath
		updated.PortraitPath = portraitPath
	} else if r.FormValue("remove_portrait") == "1" {
		updated.PortraitPath = ""
	}

	if parsedResume.Filename != "" {
		if err := h.persistUpload(ctx, parsedResume); err != nil {
			if portraitPath != "" {
				_ = h.store.DeleteUploadByPath(ctx, portraitPath)
			}
			renderErr("Resume PDF save error: " + err.Error())
			return
		}
		resumePath = parsedResume.PublicPath
		updated.ResumePath = resumePath
	} else if r.FormValue("remove_resume") == "1" {
		updated.ResumePath = ""
	}

	if err := h.store.UpdateProfile(ctx, updated); err != nil {
		if portraitPath != "" {
			_ = h.store.DeleteUploadByPath(ctx, portraitPath)
		}
		if resumePath != "" {
			_ = h.store.DeleteUploadByPath(ctx, resumePath)
		}
		renderErr("Could not save profile: " + err.Error())
		return
	}

	if existing.PortraitPath != "" && existing.PortraitPath != updated.PortraitPath {
		_ = h.store.DeleteUploadByPath(ctx, existing.PortraitPath)
	}
	if existing.ResumePath != "" && existing.ResumePath != updated.ResumePath {
		_ = h.store.DeleteUploadByPath(ctx, existing.ResumePath)
	}

	http.Redirect(w, r, "/admin/profile?saved=1", http.StatusSeeOther)
}

// --- Upload & parsing helpers ---

func (h *Handler) persistUpload(ctx context.Context, p upload.ParsedUpload) error {
	return h.store.SaveUpload(ctx, store.UploadedFile{
		Filename:  p.Filename,
		MIMEType:  p.MIMEType,
		Data:      p.Data,
		SizeBytes: p.SizeBytes,
		SHA256:    p.SHA256,
	})
}

func isAllowedAdminURL(raw string, allowMailto bool) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return len(lower) > len("https://")
	}
	if allowMailto && strings.HasPrefix(lower, "mailto:") {
		return len(lower) > len("mailto:")
	}
	return false
}

func cleanSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugSanitizeRe.ReplaceAllString(s, "")
	return strings.Trim(s, "-")
}

func parseCommaList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseValuesText(raw string) []store.ValueItem {
	var out []store.ValueItem
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		title, desc, ok := strings.Cut(line, "|")
		if !ok {
			out = append(out, store.ValueItem{Title: strings.TrimSpace(title)})
			continue
		}
		out = append(out, store.ValueItem{
			Title:       strings.TrimSpace(title),
			Description: strings.TrimSpace(desc),
		})
	}
	return out
}

func parseLinksTextValidated(raw string) ([]store.SocialLink, error) {
	var out []store.SocialLink
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		label, u, ok := strings.Cut(line, "|")
		if !ok {
			return nil, fmt.Errorf("social link %q must use format: Label | URL", line)
		}
		label, u = strings.TrimSpace(label), strings.TrimSpace(u)
		if label == "" || u == "" {
			continue
		}
		if !isAllowedAdminURL(u, true) {
			return nil, fmt.Errorf("social link %q must start with http://, https://, or mailto:", label)
		}
		out = append(out, store.SocialLink{Label: label, URL: u})
	}
	return out, nil
}
