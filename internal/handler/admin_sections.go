package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/holligen/personal-landing-page/internal/auth"
	"github.com/holligen/personal-landing-page/internal/store"
	"github.com/holligen/personal-landing-page/internal/view"
)

func parseOrderIDs(w http.ResponseWriter, r *http.Request) ([]int64, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return nil, false
	}
	rawOrder := strings.TrimSpace(r.FormValue("order"))
	if rawOrder == "" {
		http.Error(w, "missing order", http.StatusBadRequest)
		return nil, false
	}
	var ids []int64
	seen := make(map[int64]bool)
	for _, part := range strings.Split(rawOrder, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		http.Error(w, "invalid item ids", http.StatusBadRequest)
		return nil, false
	}
	return ids, true
}

// ============================================================================
// Page Sections Builder
// ============================================================================

func (h *Handler) handleAdminSections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sections, err := h.store.ListPageSections(ctx, false)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminSectionsPage(view.AdminSectionsData{
		Sections:    sections,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderSectionsListPartial(w http.ResponseWriter, r *http.Request) {
	sections, err := h.store.ListPageSections(r.Context(), false)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminSectionsList(sections))
}

func (h *Handler) handleAdminSectionsReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderPageSections(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderSectionsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
}

func (h *Handler) handleAdminSectionToggle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if _, err := h.store.TogglePageSectionEnabled(r.Context(), id); err != nil {
		http.Error(w, "failed to toggle section", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderSectionsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
}

func (h *Handler) handleAdminSectionToggleNav(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if _, err := h.store.TogglePageSectionNav(r.Context(), id); err != nil {
		http.Error(w, "failed to toggle navbar state", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderSectionsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
}

func (h *Handler) handleAdminSectionDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if err := h.store.DeleteCustomSection(r.Context(), id); err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, "failed to delete custom section", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderSectionsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
}

func (h *Handler) handleAdminSectionNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminSectionFormPage(view.AdminSectionFormData{
		Section:     store.PageSection{Kind: "custom", Enabled: true, ShowInNav: true},
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminSectionEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	sec, err := h.store.GetPageSectionByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminSectionFormPage(view.AdminSectionFormData{
		Section:     sec,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminSectionCreate(w http.ResponseWriter, r *http.Request) {
	h.saveSection(w, r, 0, true)
}

func (h *Handler) handleAdminSectionUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveSection(w, r, id, false)
}

func (h *Handler) saveSection(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	sec := store.PageSection{
		ID:        id,
		Kind:      "custom",
		Slug:      cleanSlug(r.FormValue("slug")),
		NavLabel:  strings.TrimSpace(r.FormValue("nav_label")),
		Title:     strings.TrimSpace(r.FormValue("title")),
		Subtitle:  strings.TrimSpace(r.FormValue("subtitle")),
		BodyMD:    r.FormValue("body_md"),
		Enabled:   r.FormValue("enabled") == "1",
		ShowInNav: r.FormValue("show_in_nav") == "1",
	}

	if !isNew {
		existing, err := h.store.GetPageSectionByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		sec.Kind = existing.Kind
		if sec.Kind != "custom" {
			sec.Slug = existing.Slug
		}
	}

	counts, _ := h.store.GetContactMessageCounts(ctx)
	renderErr := func(msg string) {
		render(w, r, http.StatusUnprocessableEntity, view.AdminSectionFormPage(view.AdminSectionFormData{
			Section:     sec,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       msg,
		}))
	}

	if sec.NavLabel == "" || sec.Title == "" {
		renderErr("Section name (navbar label) and heading are required.")
		return
	}
	if sec.Kind == "custom" && sec.Slug == "" {
		renderErr("A valid anchor slug is required for custom sections.")
		return
	}

	if isNew {
		if _, err := h.store.CreateCustomSection(ctx, sec); err != nil {
			renderErr("Could not create section (ensure anchor slug is unique): " + err.Error())
			return
		}
	} else {
		if err := h.store.UpdatePageSection(ctx, sec); err != nil {
			renderErr("Could not update section: " + err.Error())
			return
		}
	}

	http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
}

// ============================================================================
// Quantitative Impact Metrics
// ============================================================================

func (h *Handler) handleAdminImpact(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	items, err := h.store.ListImpactMetrics(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminImpactPage(view.AdminImpactData{
		Items:       items,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderImpactListPartial(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListImpactMetrics(r.Context())
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminImpactList(items))
}

func (h *Handler) handleAdminImpactReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderImpactMetrics(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderImpactListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/impact", http.StatusSeeOther)
}

func (h *Handler) handleAdminImpactNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminImpactFormPage(view.AdminImpactFormData{
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminImpactEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	item, err := h.store.GetImpactMetricByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminImpactFormPage(view.AdminImpactFormData{
		Item:        item,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminImpactCreate(w http.ResponseWriter, r *http.Request) {
	h.saveImpactMetric(w, r, 0, true)
}

func (h *Handler) handleAdminImpactUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveImpactMetric(w, r, id, false)
}

func (h *Handler) saveImpactMetric(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	m := store.ImpactMetric{
		ID:     id,
		Value:  strings.TrimSpace(r.FormValue("value")),
		Label:  strings.TrimSpace(r.FormValue("label")),
		Detail: strings.TrimSpace(r.FormValue("detail")),
	}
	if m.Value == "" || m.Label == "" {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminImpactFormPage(view.AdminImpactFormData{
			Item:        m,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       "Metric value and label are required.",
		}))
		return
	}
	var err error
	if isNew {
		_, err = h.store.CreateImpactMetric(r.Context(), m)
	} else {
		err = h.store.UpdateImpactMetric(r.Context(), m)
	}
	if err != nil {
		http.Error(w, "failed to save metric", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/impact", http.StatusSeeOther)
}

func (h *Handler) handleAdminImpactDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteImpactMetric(r.Context(), id)
	if isHTMX(r) {
		h.renderImpactListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/impact", http.StatusSeeOther)
}

// ============================================================================
// Career Timeline (Experience & Education)
// ============================================================================

func (h *Handler) handleAdminTimeline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	items, err := h.store.ListTimelineItems(ctx)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminTimelinePage(view.AdminTimelineData{
		Items:       items,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderTimelineListsPartial(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListTimelineItems(r.Context())
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminTimelineLists(items))
}

func (h *Handler) handleAdminTimelineReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderTimelineItems(r.Context(), ids); err != nil {
		http.Error(w, "failed to save timeline order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderTimelineListsPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/experience", http.StatusSeeOther)
}

func (h *Handler) handleAdminTimelineNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminTimelineFormPage(view.AdminTimelineFormData{
		Item:        store.TimelineItem{Category: "experience"},
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminTimelineEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	item, err := h.store.GetTimelineItemByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminTimelineFormPage(view.AdminTimelineFormData{
		Item:        item,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminTimelineCreate(w http.ResponseWriter, r *http.Request) {
	h.saveTimelineItem(w, r, 0, true)
}

func (h *Handler) handleAdminTimelineUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveTimelineItem(w, r, id, false)
}

func (h *Handler) saveTimelineItem(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	cat := strings.TrimSpace(r.FormValue("category"))
	if cat != "education" {
		cat = "experience"
	}
	item := store.TimelineItem{
		ID:           id,
		Category:     cat,
		Title:        strings.TrimSpace(r.FormValue("title")),
		Organization: strings.TrimSpace(r.FormValue("organization")),
		Location:     strings.TrimSpace(r.FormValue("location")),
		Timeframe:    strings.TrimSpace(r.FormValue("timeframe")),
		HighlightsMD: r.FormValue("highlights_md"),
	}

	if item.Title == "" || item.Organization == "" || item.Timeframe == "" {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminTimelineFormPage(view.AdminTimelineFormData{
			Item:        item,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       "Title, organization, and timeframe are required.",
		}))
		return
	}

	var err error
	if isNew {
		_, err = h.store.CreateTimelineItem(r.Context(), item)
	} else {
		err = h.store.UpdateTimelineItem(r.Context(), item)
	}
	if err != nil {
		http.Error(w, "failed to save timeline entry", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/experience", http.StatusSeeOther)
}

func (h *Handler) handleAdminTimelineDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteTimelineItem(r.Context(), id)
	if isHTMX(r) {
		h.renderTimelineListsPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/experience", http.StatusSeeOther)
}

// ============================================================================
// Technical Capabilities & Credentials
// ============================================================================

func (h *Handler) handleAdminSkills(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	groups, _ := h.store.ListSkillGroups(ctx)
	creds, _ := h.store.ListCredentials(ctx)
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminSkillsPage(view.AdminSkillsData{
		Groups:      groups,
		Credentials: creds,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderSkillGroupsPartial(w http.ResponseWriter, r *http.Request) {
	groups, err := h.store.ListSkillGroups(r.Context())
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminSkillGroupsList(groups))
}

func (h *Handler) renderCredentialsPartial(w http.ResponseWriter, r *http.Request) {
	creds, err := h.store.ListCredentials(r.Context())
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminCredentialsList(creds))
}

func (h *Handler) handleAdminSkillGroupsReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderSkillGroups(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderSkillGroupsPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/skills", http.StatusSeeOther)
}

func (h *Handler) handleAdminSkillGroupNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminSkillGroupFormPage(view.AdminSkillGroupFormData{
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminSkillGroupEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	g, err := h.store.GetSkillGroupByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminSkillGroupFormPage(view.AdminSkillGroupFormData{
		Group:       g,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminSkillGroupCreate(w http.ResponseWriter, r *http.Request) {
	h.saveSkillGroup(w, r, 0, true)
}

func (h *Handler) handleAdminSkillGroupUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveSkillGroup(w, r, id, false)
}

func (h *Handler) saveSkillGroup(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	g := store.SkillGroup{
		ID:     id,
		Name:   strings.TrimSpace(r.FormValue("name")),
		Skills: parseCommaList(r.FormValue("skills")),
	}
	if g.Name == "" || len(g.Skills) == 0 {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminSkillGroupFormPage(view.AdminSkillGroupFormData{
			Group:       g,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       "Category name and at least one skill are required.",
		}))
		return
	}
	var err error
	if isNew {
		_, err = h.store.CreateSkillGroup(r.Context(), g)
	} else {
		err = h.store.UpdateSkillGroup(r.Context(), g)
	}
	if err != nil {
		http.Error(w, "failed to save skill category", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/skills", http.StatusSeeOther)
}

func (h *Handler) handleAdminSkillGroupDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteSkillGroup(r.Context(), id)
	if isHTMX(r) {
		h.renderSkillGroupsPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/skills", http.StatusSeeOther)
}

func (h *Handler) handleAdminCredentialsReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderCredentials(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderCredentialsPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/skills", http.StatusSeeOther)
}

func (h *Handler) handleAdminCredentialNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminCredentialFormPage(view.AdminCredentialFormData{
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminCredentialEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	c, err := h.store.GetCredentialByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminCredentialFormPage(view.AdminCredentialFormData{
		Cred:        c,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminCredentialCreate(w http.ResponseWriter, r *http.Request) {
	h.saveCredential(w, r, 0, true)
}

func (h *Handler) handleAdminCredentialUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveCredential(w, r, id, false)
}

func (h *Handler) saveCredential(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	c := store.Credential{
		ID:        id,
		Title:     strings.TrimSpace(r.FormValue("title")),
		Issuer:    strings.TrimSpace(r.FormValue("issuer")),
		Timeframe: strings.TrimSpace(r.FormValue("timeframe")),
		URL:       strings.TrimSpace(r.FormValue("url")),
	}
	renderErr := func(msg string) {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminCredentialFormPage(view.AdminCredentialFormData{
			Cred:        c,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       msg,
		}))
	}
	if c.Title == "" || c.Issuer == "" {
		renderErr("Credential title and issuer are required.")
		return
	}
	if c.URL != "" && !isAllowedAdminURL(c.URL, false) {
		renderErr("Verification URL must start with http:// or https://.")
		return
	}
	var err error
	if isNew {
		_, err = h.store.CreateCredential(r.Context(), c)
	} else {
		err = h.store.UpdateCredential(r.Context(), c)
	}
	if err != nil {
		http.Error(w, "failed to save credential", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/skills", http.StatusSeeOther)
}

func (h *Handler) handleAdminCredentialDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteCredential(r.Context(), id)
	if isHTMX(r) {
		h.renderCredentialsPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/skills", http.StatusSeeOther)
}

// ============================================================================
// Field Leadership, Conferences & Speaking
// ============================================================================

func (h *Handler) handleAdminSpeaking(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	items, _ := h.store.ListSpeakingItems(ctx)
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminSpeakingPage(view.AdminSpeakingData{
		Items:       items,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderSpeakingListPartial(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListSpeakingItems(r.Context())
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminSpeakingList(items))
}

func (h *Handler) handleAdminSpeakingReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderSpeakingItems(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderSpeakingListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/speaking", http.StatusSeeOther)
}

func (h *Handler) handleAdminSpeakingNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminSpeakingFormPage(view.AdminSpeakingFormData{
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminSpeakingEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	sp, err := h.store.GetSpeakingItemByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminSpeakingFormPage(view.AdminSpeakingFormData{
		Item:        sp,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminSpeakingCreate(w http.ResponseWriter, r *http.Request) {
	h.saveSpeakingItem(w, r, 0, true)
}

func (h *Handler) handleAdminSpeakingUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveSpeakingItem(w, r, id, false)
}

func (h *Handler) saveSpeakingItem(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	sp := store.SpeakingItem{
		ID:           id,
		Title:        strings.TrimSpace(r.FormValue("title")),
		Organization: strings.TrimSpace(r.FormValue("organization")),
		Badge:        strings.TrimSpace(r.FormValue("badge")),
		Location:     strings.TrimSpace(r.FormValue("location")),
		Timeframe:    strings.TrimSpace(r.FormValue("timeframe")),
		Summary:      strings.TrimSpace(r.FormValue("summary")),
		URL:          strings.TrimSpace(r.FormValue("url")),
	}
	renderErr := func(msg string) {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminSpeakingFormPage(view.AdminSpeakingFormData{
			Item:        sp,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       msg,
		}))
	}
	if sp.Title == "" || sp.Organization == "" || sp.Summary == "" {
		renderErr("Title, organization, and summary are required.")
		return
	}
	if sp.URL != "" && !isAllowedAdminURL(sp.URL, false) {
		renderErr("Reference URL must start with http:// or https://.")
		return
	}
	var err error
	if isNew {
		_, err = h.store.CreateSpeakingItem(r.Context(), sp)
	} else {
		err = h.store.UpdateSpeakingItem(r.Context(), sp)
	}
	if err != nil {
		http.Error(w, "failed to save engagement", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/speaking", http.StatusSeeOther)
}

func (h *Handler) handleAdminSpeakingDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteSpeakingItem(r.Context(), id)
	if isHTMX(r) {
		h.renderSpeakingListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/speaking", http.StatusSeeOther)
}

// ============================================================================
// Endorsements / Testimonials
// ============================================================================

func (h *Handler) handleAdminTestimonials(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	items, _ := h.store.ListTestimonials(ctx)
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminTestimonialsPage(view.AdminTestimonialsData{
		Items:       items,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderTestimonialsListPartial(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListTestimonials(r.Context())
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminTestimonialsList(items))
}

func (h *Handler) handleAdminTestimonialsReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderTestimonials(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderTestimonialsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/testimonials", http.StatusSeeOther)
}

func (h *Handler) handleAdminTestimonialNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminTestimonialFormPage(view.AdminTestimonialFormData{
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminTestimonialEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	item, err := h.store.GetTestimonialByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminTestimonialFormPage(view.AdminTestimonialFormData{
		Item:        item,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminTestimonialCreate(w http.ResponseWriter, r *http.Request) {
	h.saveTestimonial(w, r, 0, true)
}

func (h *Handler) handleAdminTestimonialUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveTestimonial(w, r, id, false)
}

func (h *Handler) saveTestimonial(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	t := store.Testimonial{
		ID:         id,
		Quote:      strings.TrimSpace(r.FormValue("quote")),
		AuthorName: strings.TrimSpace(r.FormValue("author_name")),
		AuthorRole: strings.TrimSpace(r.FormValue("author_role")),
	}
	if t.Quote == "" || t.AuthorName == "" {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminTestimonialFormPage(view.AdminTestimonialFormData{
			Item:        t,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       "Quote and author name are required.",
		}))
		return
	}
	var err error
	if isNew {
		_, err = h.store.CreateTestimonial(r.Context(), t)
	} else {
		err = h.store.UpdateTestimonial(r.Context(), t)
	}
	if err != nil {
		http.Error(w, "failed to save endorsement", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/testimonials", http.StatusSeeOther)
}

func (h *Handler) handleAdminTestimonialDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteTestimonial(r.Context(), id)
	if isHTMX(r) {
		h.renderTestimonialsListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/testimonials", http.StatusSeeOther)
}

// ============================================================================
// Writing & Research CRUD
// ============================================================================

func (h *Handler) handleAdminWriting(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	posts, err := h.store.ListWritingPosts(ctx, false)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(ctx)
	render(w, r, http.StatusOK, view.AdminWritingPage(view.AdminWritingData{
		Posts:       posts,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) renderWritingListPartial(w http.ResponseWriter, r *http.Request) {
	posts, err := h.store.ListWritingPosts(r.Context(), false)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, view.AdminWritingList(posts))
}

func (h *Handler) handleAdminWritingReorder(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseOrderIDs(w, r)
	if !ok {
		return
	}
	if err := h.store.ReorderWritingPosts(r.Context(), ids); err != nil {
		http.Error(w, "failed to save order", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		h.renderWritingListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/writing", http.StatusSeeOther)
}

func (h *Handler) handleAdminWritingNew(w http.ResponseWriter, r *http.Request) {
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminWritingFormPage(view.AdminWritingFormData{
		Post:        store.WritingPost{Published: true},
		IsNew:       true,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminWritingEdit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	post, err := h.store.GetWritingPostByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, _ := h.store.GetContactMessageCounts(r.Context())
	render(w, r, http.StatusOK, view.AdminWritingFormPage(view.AdminWritingFormData{
		Post:        post,
		IsNew:       false,
		UnreadCount: counts.Unread,
		CSRFToken:   auth.CSRFToken(r),
	}))
}

func (h *Handler) handleAdminWritingCreate(w http.ResponseWriter, r *http.Request) {
	h.saveWritingPost(w, r, 0, true)
}

func (h *Handler) handleAdminWritingUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	h.saveWritingPost(w, r, id, false)
}

func (h *Handler) saveWritingPost(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	wp := store.WritingPost{
		ID:            id,
		Title:         strings.TrimSpace(r.FormValue("title")),
		Slug:          cleanSlug(r.FormValue("slug")),
		Category:      strings.TrimSpace(r.FormValue("category")),
		PublishedDate: strings.TrimSpace(r.FormValue("published_date")),
		Summary:       strings.TrimSpace(r.FormValue("summary")),
		BodyMD:        r.FormValue("body_md"),
		ExternalURL:   strings.TrimSpace(r.FormValue("external_url")),
		Published:     r.FormValue("published") == "1",
	}

	renderErr := func(msg string) {
		counts, _ := h.store.GetContactMessageCounts(r.Context())
		render(w, r, http.StatusUnprocessableEntity, view.AdminWritingFormPage(view.AdminWritingFormData{
			Post:        wp,
			IsNew:       isNew,
			UnreadCount: counts.Unread,
			CSRFToken:   auth.CSRFToken(r),
			Error:       msg,
		}))
	}

	if wp.Title == "" || wp.Slug == "" || wp.Summary == "" {
		renderErr("Title, URL slug, and summary are required.")
		return
	}
	if wp.ExternalURL != "" && !isAllowedAdminURL(wp.ExternalURL, false) {
		renderErr("External URL must start with http:// or https://.")
		return
	}

	if isNew {
		if _, err := h.store.CreateWritingPost(r.Context(), wp); err != nil {
			renderErr("Could not create post (ensure slug is unique): " + err.Error())
			return
		}
	} else {
		if err := h.store.UpdateWritingPost(r.Context(), wp); err != nil {
			renderErr("Could not update post: " + err.Error())
			return
		}
	}

	http.Redirect(w, r, "/admin/writing", http.StatusSeeOther)
}

func (h *Handler) handleAdminWritingTogglePublished(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if _, err := h.store.ToggleWritingPostPublished(r.Context(), id); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	h.renderWritingListPartial(w, r)
}

func (h *Handler) handleAdminWritingDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = h.store.DeleteWritingPost(r.Context(), id)
	if isHTMX(r) {
		h.renderWritingListPartial(w, r)
		return
	}
	http.Redirect(w, r, "/admin/writing", http.StatusSeeOther)
}
