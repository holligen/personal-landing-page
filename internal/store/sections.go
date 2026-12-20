package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

func (s *Store) reorderTable(ctx context.Context, table string, hasUpdatedAt bool, orderedIDs []int64) error {
	switch table {
	case "page_sections", "projects", "impact_metrics", "timeline_items",
		"skill_groups", "credentials", "writing_posts", "speaking_items", "testimonials":
	default:
		return fmt.Errorf("unsupported table for reorder: %s", table)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt := "UPDATE " + table + " SET sort_order = ? WHERE id = ?"
	if hasUpdatedAt {
		stmt = "UPDATE " + table + " SET sort_order = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?"
	}
	for idx, id := range orderedIDs {
		if _, err := tx.ExecContext(ctx, stmt, idx+1, id); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("reorder %s id=%d: %w", table, id, err)
		}
	}
	return tx.Commit()
}

func (s *Store) nextSortOrder(ctx context.Context, table string) int {
	var next int
	_ = s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(sort_order), 0) + 1 FROM "+table).Scan(&next)
	if next <= 0 {
		return 1
	}
	return next
}

func (s *Store) ReorderProjects(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "projects", true, orderedIDs)
}

// --- Page Sections ---

func (s *Store) ListPageSections(ctx context.Context, enabledOnly bool) ([]PageSection, error) {
	query := `
		SELECT id, slug, kind, nav_label, title, subtitle, body_md, enabled, show_in_nav, sort_order, updated_at
		FROM page_sections
	`
	if enabledOnly {
		query += " WHERE enabled = 1"
	}
	query += " ORDER BY sort_order ASC, id ASC"

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list page sections: %w", err)
	}
	defer rows.Close()

	var out []PageSection
	for rows.Next() {
		sec, err := scanPageSection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sec)
	}
	return out, rows.Err()
}

func (s *Store) GetPageSectionByID(ctx context.Context, id int64) (PageSection, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, slug, kind, nav_label, title, subtitle, body_md, enabled, show_in_nav, sort_order, updated_at
		FROM page_sections
		WHERE id = ?
	`, id)
	sec, err := scanPageSection(row)
	if errors.Is(err, sql.ErrNoRows) {
		return PageSection{}, ErrNotFound
	}
	if err != nil {
		return PageSection{}, fmt.Errorf("get page section: %w", err)
	}
	return sec, nil
}

func (s *Store) CreateCustomSection(ctx context.Context, sec PageSection) (int64, error) {
	nextOrder := s.nextSortOrder(ctx, "page_sections")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO page_sections (slug, kind, nav_label, title, subtitle, body_md, enabled, show_in_nav, sort_order)
		VALUES (?, 'custom', ?, ?, ?, ?, ?, ?, ?)
	`, sec.Slug, sec.NavLabel, sec.Title, sec.Subtitle, sec.BodyMD, boolToInt(sec.Enabled), boolToInt(sec.ShowInNav), nextOrder)
	if err != nil {
		return 0, fmt.Errorf("create custom section: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) UpdatePageSection(ctx context.Context, sec PageSection) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE page_sections
		SET slug = CASE WHEN kind = 'custom' THEN ? ELSE slug END,
		    nav_label = ?,
		    title = ?,
		    subtitle = ?,
		    body_md = ?,
		    enabled = ?,
		    show_in_nav = ?,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, sec.Slug, sec.NavLabel, sec.Title, sec.Subtitle, sec.BodyMD, boolToInt(sec.Enabled), boolToInt(sec.ShowInNav), sec.ID)
	if err != nil {
		return fmt.Errorf("update page section: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) TogglePageSectionEnabled(ctx context.Context, id int64) (PageSection, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE page_sections
		SET enabled = CASE WHEN enabled = 1 THEN 0 ELSE 1 END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, id)
	if err != nil {
		return PageSection{}, fmt.Errorf("toggle page section: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PageSection{}, ErrNotFound
	}
	return s.GetPageSectionByID(ctx, id)
}

func (s *Store) TogglePageSectionNav(ctx context.Context, id int64) (PageSection, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE page_sections
		SET show_in_nav = CASE WHEN show_in_nav = 1 THEN 0 ELSE 1 END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, id)
	if err != nil {
		return PageSection{}, fmt.Errorf("toggle section nav: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PageSection{}, ErrNotFound
	}
	return s.GetPageSectionByID(ctx, id)
}

func (s *Store) ReorderPageSections(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "page_sections", true, orderedIDs)
}

func (s *Store) DeleteCustomSection(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM page_sections WHERE id = ? AND kind = 'custom'", id)
	if err != nil {
		return fmt.Errorf("delete custom section: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanPageSection(r rowScanner) (PageSection, error) {
	var sec PageSection
	var enabled, showInNav int
	err := r.Scan(
		&sec.ID, &sec.Slug, &sec.Kind, &sec.NavLabel, &sec.Title,
		&sec.Subtitle, &sec.BodyMD, &enabled, &showInNav, &sec.SortOrder, &sec.UpdatedAt,
	)
	if err != nil {
		return PageSection{}, err
	}
	sec.Enabled = enabled == 1
	sec.ShowInNav = showInNav == 1
	return sec, nil
}

// --- Impact Metrics ---

func (s *Store) ListImpactMetrics(ctx context.Context) ([]ImpactMetric, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, value, label, detail, sort_order FROM impact_metrics ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list impact metrics: %w", err)
	}
	defer rows.Close()

	var out []ImpactMetric
	for rows.Next() {
		var m ImpactMetric
		if err := rows.Scan(&m.ID, &m.Value, &m.Label, &m.Detail, &m.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetImpactMetricByID(ctx context.Context, id int64) (ImpactMetric, error) {
	var m ImpactMetric
	err := s.db.QueryRowContext(ctx, `
		SELECT id, value, label, detail, sort_order FROM impact_metrics WHERE id = ?
	`, id).Scan(&m.ID, &m.Value, &m.Label, &m.Detail, &m.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return ImpactMetric{}, ErrNotFound
	}
	return m, err
}

func (s *Store) CreateImpactMetric(ctx context.Context, m ImpactMetric) (int64, error) {
	order := s.nextSortOrder(ctx, "impact_metrics")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO impact_metrics (value, label, detail, sort_order) VALUES (?, ?, ?, ?)
	`, m.Value, m.Label, m.Detail, order)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateImpactMetric(ctx context.Context, m ImpactMetric) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE impact_metrics SET value = ?, label = ?, detail = ? WHERE id = ?
	`, m.Value, m.Label, m.Detail, m.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteImpactMetric(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM impact_metrics WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderImpactMetrics(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "impact_metrics", false, orderedIDs)
}

// --- Career Timeline (Experience & Education) ---

func (s *Store) ListTimelineItems(ctx context.Context) ([]TimelineItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, category, title, organization, location, timeframe, highlights_md, sort_order
		FROM timeline_items
		ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list timeline items: %w", err)
	}
	defer rows.Close()

	var out []TimelineItem
	for rows.Next() {
		var item TimelineItem
		if err := rows.Scan(
			&item.ID, &item.Category, &item.Title, &item.Organization,
			&item.Location, &item.Timeframe, &item.HighlightsMD, &item.SortOrder,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetTimelineItemByID(ctx context.Context, id int64) (TimelineItem, error) {
	var item TimelineItem
	err := s.db.QueryRowContext(ctx, `
		SELECT id, category, title, organization, location, timeframe, highlights_md, sort_order
		FROM timeline_items WHERE id = ?
	`, id).Scan(
		&item.ID, &item.Category, &item.Title, &item.Organization,
		&item.Location, &item.Timeframe, &item.HighlightsMD, &item.SortOrder,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return TimelineItem{}, ErrNotFound
	}
	return item, err
}

func (s *Store) CreateTimelineItem(ctx context.Context, item TimelineItem) (int64, error) {
	order := s.nextSortOrder(ctx, "timeline_items")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO timeline_items (category, title, organization, location, timeframe, highlights_md, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, item.Category, item.Title, item.Organization, item.Location, item.Timeframe, item.HighlightsMD, order)
	if err != nil {
		return 0, fmt.Errorf("create timeline item: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTimelineItem(ctx context.Context, item TimelineItem) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE timeline_items
		SET category = ?, title = ?, organization = ?, location = ?, timeframe = ?, highlights_md = ?
		WHERE id = ?
	`, item.Category, item.Title, item.Organization, item.Location, item.Timeframe, item.HighlightsMD, item.ID)
	if err != nil {
		return fmt.Errorf("update timeline item: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteTimelineItem(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM timeline_items WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderTimelineItems(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "timeline_items", false, orderedIDs)
}

// --- Skills & Credentials ---

func (s *Store) ListSkillGroups(ctx context.Context) ([]SkillGroup, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, skills_json, sort_order FROM skill_groups ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list skill groups: %w", err)
	}
	defer rows.Close()

	var out []SkillGroup
	for rows.Next() {
		var sg SkillGroup
		var raw string
		if err := rows.Scan(&sg.ID, &sg.Name, &raw, &sg.SortOrder); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &sg.Skills)
		out = append(out, sg)
	}
	return out, rows.Err()
}

func (s *Store) GetSkillGroupByID(ctx context.Context, id int64) (SkillGroup, error) {
	var sg SkillGroup
	var raw string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, skills_json, sort_order FROM skill_groups WHERE id = ?
	`, id).Scan(&sg.ID, &sg.Name, &raw, &sg.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return SkillGroup{}, ErrNotFound
	}
	if err != nil {
		return SkillGroup{}, err
	}
	_ = json.Unmarshal([]byte(raw), &sg.Skills)
	return sg, nil
}

func (s *Store) CreateSkillGroup(ctx context.Context, sg SkillGroup) (int64, error) {
	b, err := json.Marshal(sg.Skills)
	if err != nil {
		return 0, err
	}
	order := s.nextSortOrder(ctx, "skill_groups")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO skill_groups (name, skills_json, sort_order) VALUES (?, ?, ?)
	`, sg.Name, string(b), order)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateSkillGroup(ctx context.Context, sg SkillGroup) error {
	b, err := json.Marshal(sg.Skills)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE skill_groups SET name = ?, skills_json = ? WHERE id = ?
	`, sg.Name, string(b), sg.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteSkillGroup(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM skill_groups WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderSkillGroups(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "skill_groups", false, orderedIDs)
}

func (s *Store) ListCredentials(ctx context.Context) ([]Credential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, issuer, timeframe, url, sort_order FROM credentials ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	defer rows.Close()

	var out []Credential
	for rows.Next() {
		var c Credential
		if err := rows.Scan(&c.ID, &c.Title, &c.Issuer, &c.Timeframe, &c.URL, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCredentialByID(ctx context.Context, id int64) (Credential, error) {
	var c Credential
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title, issuer, timeframe, url, sort_order FROM credentials WHERE id = ?
	`, id).Scan(&c.ID, &c.Title, &c.Issuer, &c.Timeframe, &c.URL, &c.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return Credential{}, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateCredential(ctx context.Context, c Credential) (int64, error) {
	order := s.nextSortOrder(ctx, "credentials")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO credentials (title, issuer, timeframe, url, sort_order) VALUES (?, ?, ?, ?, ?)
	`, c.Title, c.Issuer, c.Timeframe, c.URL, order)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateCredential(ctx context.Context, c Credential) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE credentials SET title = ?, issuer = ?, timeframe = ?, url = ? WHERE id = ?
	`, c.Title, c.Issuer, c.Timeframe, c.URL, c.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteCredential(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM credentials WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderCredentials(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "credentials", false, orderedIDs)
}

// --- Writing Posts ---

func (s *Store) ListWritingPosts(ctx context.Context, publishedOnly bool) ([]WritingPost, error) {
	query := `
		SELECT id, slug, title, category, published_date, summary, body_md, external_url,
		       published, sort_order, created_at, updated_at
		FROM writing_posts
	`
	if publishedOnly {
		query += " WHERE published = 1"
	}
	query += " ORDER BY sort_order ASC, id ASC"

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list writing posts: %w", err)
	}
	defer rows.Close()

	var out []WritingPost
	for rows.Next() {
		wp, err := scanWritingPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, wp)
	}
	return out, rows.Err()
}

func (s *Store) GetWritingPostBySlug(ctx context.Context, slug string, publishedOnly bool) (WritingPost, error) {
	query := `
		SELECT id, slug, title, category, published_date, summary, body_md, external_url,
		       published, sort_order, created_at, updated_at
		FROM writing_posts
		WHERE slug = ?
	`
	if publishedOnly {
		query += " AND published = 1"
	}
	wp, err := scanWritingPost(s.db.QueryRowContext(ctx, query, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return WritingPost{}, ErrNotFound
	}
	return wp, err
}

func (s *Store) GetWritingPostByID(ctx context.Context, id int64) (WritingPost, error) {
	wp, err := scanWritingPost(s.db.QueryRowContext(ctx, `
		SELECT id, slug, title, category, published_date, summary, body_md, external_url,
		       published, sort_order, created_at, updated_at
		FROM writing_posts WHERE id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return WritingPost{}, ErrNotFound
	}
	return wp, err
}

func (s *Store) CreateWritingPost(ctx context.Context, wp WritingPost) (int64, error) {
	order := s.nextSortOrder(ctx, "writing_posts")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO writing_posts (slug, title, category, published_date, summary, body_md, external_url, published, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, wp.Slug, wp.Title, wp.Category, wp.PublishedDate, wp.Summary, wp.BodyMD, wp.ExternalURL, boolToInt(wp.Published), order)
	if err != nil {
		return 0, fmt.Errorf("create writing post: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) UpdateWritingPost(ctx context.Context, wp WritingPost) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE writing_posts
		SET slug = ?, title = ?, category = ?, published_date = ?, summary = ?, body_md = ?,
		    external_url = ?, published = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, wp.Slug, wp.Title, wp.Category, wp.PublishedDate, wp.Summary, wp.BodyMD,
		wp.ExternalURL, boolToInt(wp.Published), wp.ID)
	if err != nil {
		return fmt.Errorf("update writing post: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ToggleWritingPostPublished(ctx context.Context, id int64) (WritingPost, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE writing_posts
		SET published = CASE WHEN published = 1 THEN 0 ELSE 1 END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, id)
	if err != nil {
		return WritingPost{}, err
	}
	return s.GetWritingPostByID(ctx, id)
}

func (s *Store) DeleteWritingPost(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM writing_posts WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderWritingPosts(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "writing_posts", true, orderedIDs)
}

func scanWritingPost(r rowScanner) (WritingPost, error) {
	var wp WritingPost
	var pub int
	err := r.Scan(
		&wp.ID, &wp.Slug, &wp.Title, &wp.Category, &wp.PublishedDate,
		&wp.Summary, &wp.BodyMD, &wp.ExternalURL, &pub, &wp.SortOrder,
		&wp.CreatedAt, &wp.UpdatedAt,
	)
	if err != nil {
		return WritingPost{}, err
	}
	wp.Published = pub == 1
	return wp, nil
}

// --- Speaking & Field Leadership ---

func (s *Store) ListSpeakingItems(ctx context.Context) ([]SpeakingItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, organization, badge, location, timeframe, summary, url, sort_order
		FROM speaking_items ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list speaking items: %w", err)
	}
	defer rows.Close()

	var out []SpeakingItem
	for rows.Next() {
		var sp SpeakingItem
		if err := rows.Scan(
			&sp.ID, &sp.Title, &sp.Organization, &sp.Badge,
			&sp.Location, &sp.Timeframe, &sp.Summary, &sp.URL, &sp.SortOrder,
		); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (s *Store) GetSpeakingItemByID(ctx context.Context, id int64) (SpeakingItem, error) {
	var sp SpeakingItem
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title, organization, badge, location, timeframe, summary, url, sort_order
		FROM speaking_items WHERE id = ?
	`, id).Scan(
		&sp.ID, &sp.Title, &sp.Organization, &sp.Badge,
		&sp.Location, &sp.Timeframe, &sp.Summary, &sp.URL, &sp.SortOrder,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SpeakingItem{}, ErrNotFound
	}
	return sp, err
}

func (s *Store) CreateSpeakingItem(ctx context.Context, sp SpeakingItem) (int64, error) {
	order := s.nextSortOrder(ctx, "speaking_items")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO speaking_items (title, organization, badge, location, timeframe, summary, url, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, sp.Title, sp.Organization, sp.Badge, sp.Location, sp.Timeframe, sp.Summary, sp.URL, order)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateSpeakingItem(ctx context.Context, sp SpeakingItem) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE speaking_items
		SET title = ?, organization = ?, badge = ?, location = ?, timeframe = ?, summary = ?, url = ?
		WHERE id = ?
	`, sp.Title, sp.Organization, sp.Badge, sp.Location, sp.Timeframe, sp.Summary, sp.URL, sp.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteSpeakingItem(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM speaking_items WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderSpeakingItems(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "speaking_items", false, orderedIDs)
}

// --- Testimonials ---

func (s *Store) ListTestimonials(ctx context.Context) ([]Testimonial, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, quote, author_name, author_role, sort_order
		FROM testimonials ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list testimonials: %w", err)
	}
	defer rows.Close()

	var out []Testimonial
	for rows.Next() {
		var t Testimonial
		if err := rows.Scan(&t.ID, &t.Quote, &t.AuthorName, &t.AuthorRole, &t.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTestimonialByID(ctx context.Context, id int64) (Testimonial, error) {
	var t Testimonial
	err := s.db.QueryRowContext(ctx, `
		SELECT id, quote, author_name, author_role, sort_order FROM testimonials WHERE id = ?
	`, id).Scan(&t.ID, &t.Quote, &t.AuthorName, &t.AuthorRole, &t.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return Testimonial{}, ErrNotFound
	}
	return t, err
}

func (s *Store) CreateTestimonial(ctx context.Context, t Testimonial) (int64, error) {
	order := s.nextSortOrder(ctx, "testimonials")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO testimonials (quote, author_name, author_role, sort_order)
		VALUES (?, ?, ?, ?)
	`, t.Quote, t.AuthorName, t.AuthorRole, order)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTestimonial(ctx context.Context, t Testimonial) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE testimonials SET quote = ?, author_name = ?, author_role = ? WHERE id = ?
	`, t.Quote, t.AuthorName, t.AuthorRole, t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteTestimonial(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM testimonials WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderTestimonials(ctx context.Context, orderedIDs []int64) error {
	return s.reorderTable(ctx, "testimonials", false, orderedIDs)
}
