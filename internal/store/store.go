package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrNotFound = errors.New("record not found")

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// --- Profile ---

func (s *Store) GetProfile(ctx context.Context) (Profile, error) {
	var p Profile
	var valuesJSON, linksJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, tagline, location, availability, hero_intro, bio_md, values_json, portrait_path, resume_path, links_json, updated_at
		FROM profile
		WHERE id = 1
	`).Scan(
		&p.ID, &p.Name, &p.Tagline, &p.Location, &p.Availability,
		&p.HeroIntro, &p.BioMD, &valuesJSON, &p.PortraitPath, &p.ResumePath, &linksJSON, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, ErrNotFound
	}
	if err != nil {
		return Profile{}, fmt.Errorf("get profile: %w", err)
	}
	if err := json.Unmarshal([]byte(valuesJSON), &p.Values); err != nil {
		p.Values = nil
	}
	if err := json.Unmarshal([]byte(linksJSON), &p.Links); err != nil {
		p.Links = nil
	}
	return p, nil
}

func (s *Store) UpdateProfile(ctx context.Context, p Profile) error {
	valuesJSON, err := json.Marshal(p.Values)
	if err != nil {
		return fmt.Errorf("marshal values: %w", err)
	}
	linksJSON, err := json.Marshal(p.Links)
	if err != nil {
		return fmt.Errorf("marshal links: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE profile
		SET name = ?, tagline = ?, location = ?, availability = ?, hero_intro = ?,
		    bio_md = ?, values_json = ?, portrait_path = ?, resume_path = ?, links_json = ?,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = 1
	`, p.Name, p.Tagline, p.Location, p.Availability, p.HeroIntro,
		p.BioMD, string(valuesJSON), p.PortraitPath, p.ResumePath, string(linksJSON))
	if err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	return nil
}

// --- Projects ---

func (s *Store) ListProjects(ctx context.Context, publishedOnly bool, tagFilter string) ([]Project, error) {
	query := `
		SELECT id, slug, title, role, timeframe, summary, body_md, cover_image_path,
		       tags_json, repo_url, live_url, featured, published, sort_order, created_at, updated_at
		FROM projects
	`
	if publishedOnly {
		query += " WHERE published = 1"
	}
	query += " ORDER BY sort_order ASC, id ASC"

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	tagFilter = strings.TrimSpace(strings.ToLower(tagFilter))
	var projects []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		if tagFilter != "" && !hasTag(p.Tags, tagFilter) {
			continue
		}
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return projects, nil
}

func (s *Store) ListAllTags(ctx context.Context, publishedOnly bool) ([]string, error) {
	projects, err := s.ListProjects(ctx, publishedOnly, "")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]string)
	for _, p := range projects {
		for _, t := range p.Tags {
			trimmed := strings.TrimSpace(t)
			if trimmed == "" {
				continue
			}
			key := strings.ToLower(trimmed)
			if _, ok := seen[key]; !ok {
				seen[key] = trimmed
			}
		}
	}
	tags := make([]string, 0, len(seen))
	for _, v := range seen {
		tags = append(tags, v)
	}
	sort.Strings(tags)
	return tags, nil
}

func (s *Store) GetProjectBySlug(ctx context.Context, slug string, publishedOnly bool) (Project, error) {
	query := `
		SELECT id, slug, title, role, timeframe, summary, body_md, cover_image_path,
		       tags_json, repo_url, live_url, featured, published, sort_order, created_at, updated_at
		FROM projects
		WHERE slug = ?
	`
	if publishedOnly {
		query += " AND published = 1"
	}

	row := s.db.QueryRowContext(ctx, query, slug)
	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("get project by slug: %w", err)
	}
	return p, nil
}

func (s *Store) GetProjectByID(ctx context.Context, id int64) (Project, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, slug, title, role, timeframe, summary, body_md, cover_image_path,
		       tags_json, repo_url, live_url, featured, published, sort_order, created_at, updated_at
		FROM projects
		WHERE id = ?
	`, id)
	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("get project by id: %w", err)
	}
	return p, nil
}

func (s *Store) CreateProject(ctx context.Context, p Project) (int64, error) {
	tagsJSON, err := json.Marshal(p.Tags)
	if err != nil {
		return 0, fmt.Errorf("marshal tags: %w", err)
	}
	sortOrder := p.SortOrder
	if sortOrder <= 0 {
		_ = s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(sort_order), 0) + 1 FROM projects").Scan(&sortOrder)
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO projects (slug, title, role, timeframe, summary, body_md, cover_image_path,
		                      tags_json, repo_url, live_url, featured, published, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, p.Slug, p.Title, p.Role, p.Timeframe, p.Summary, p.BodyMD, p.CoverImagePath,
		string(tagsJSON), p.RepoURL, p.LiveURL, boolToInt(p.Featured), boolToInt(p.Published), sortOrder)
	if err != nil {
		return 0, fmt.Errorf("create project: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) UpdateProject(ctx context.Context, p Project) error {
	tagsJSON, err := json.Marshal(p.Tags)
	if err != nil {
		return fmt.Errorf("marshal tags: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE projects
		SET slug = ?, title = ?, role = ?, timeframe = ?, summary = ?, body_md = ?,
		    cover_image_path = ?, tags_json = ?, repo_url = ?, live_url = ?,
		    featured = ?, published = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, p.Slug, p.Title, p.Role, p.Timeframe, p.Summary, p.BodyMD,
		p.CoverImagePath, string(tagsJSON), p.RepoURL, p.LiveURL,
		boolToInt(p.Featured), boolToInt(p.Published), p.ID)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ToggleProjectPublished(ctx context.Context, id int64) (Project, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE projects
		SET published = CASE WHEN published = 1 THEN 0 ELSE 1 END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, id)
	if err != nil {
		return Project{}, fmt.Errorf("toggle published: %w", err)
	}
	return s.GetProjectByID(ctx, id)
}

func (s *Store) ToggleProjectFeatured(ctx context.Context, id int64) (Project, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE projects
		SET featured = CASE WHEN featured = 1 THEN 0 ELSE 1 END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, id)
	if err != nil {
		return Project{}, fmt.Errorf("toggle featured: %w", err)
	}
	return s.GetProjectByID(ctx, id)
}

func (s *Store) DeleteProject(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM projects WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Contact Messages ---

func (s *Store) CreateContactMessage(ctx context.Context, m ContactMessage) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO contact_messages (name, email, subject, message, status, ip_hash)
		VALUES (?, ?, ?, ?, 'unread', ?)
	`, m.Name, m.Email, m.Subject, m.Message, m.IPHash)
	if err != nil {
		return 0, fmt.Errorf("create contact message: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) ListContactMessages(ctx context.Context, statusFilter string) ([]ContactMessage, error) {
	query := `
		SELECT id, name, email, subject, message, status, ip_hash, created_at
		FROM contact_messages
	`
	var args []any
	if statusFilter != "" && statusFilter != "all" {
		query += " WHERE status = ?"
		args = append(args, statusFilter)
	}
	query += " ORDER BY created_at DESC, id DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list contact messages: %w", err)
	}
	defer rows.Close()

	var msgs []ContactMessage
	for rows.Next() {
		var m ContactMessage
		if err := rows.Scan(&m.ID, &m.Name, &m.Email, &m.Subject, &m.Message, &m.Status, &m.IPHash, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan contact message: %w", err)
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func (s *Store) GetContactMessageCounts(ctx context.Context) (MessageCounts, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT status, COUNT(1) FROM contact_messages GROUP BY status
	`)
	if err != nil {
		return MessageCounts{}, fmt.Errorf("count messages: %w", err)
	}
	defer rows.Close()

	var c MessageCounts
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return MessageCounts{}, err
		}
		c.All += n
		switch status {
		case "unread":
			c.Unread = n
		case "read":
			c.Read = n
		case "archived":
			c.Archived = n
		}
	}
	return c, rows.Err()
}

func (s *Store) UpdateContactMessageStatus(ctx context.Context, id int64, status string) (ContactMessage, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE contact_messages SET status = ? WHERE id = ?", status, id)
	if err != nil {
		return ContactMessage{}, fmt.Errorf("update message status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ContactMessage{}, ErrNotFound
	}
	var m ContactMessage
	err = s.db.QueryRowContext(ctx, `
		SELECT id, name, email, subject, message, status, ip_hash, created_at
		FROM contact_messages WHERE id = ?
	`, id).Scan(&m.ID, &m.Name, &m.Email, &m.Subject, &m.Message, &m.Status, &m.IPHash, &m.CreatedAt)
	if err != nil {
		return ContactMessage{}, err
	}
	return m, nil
}

func (s *Store) DeleteContactMessage(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM contact_messages WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete message: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Sessions ---

func (s *Store) CreateSession(ctx context.Context, sess Session) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, csrf_token, expires_at)
		VALUES (?, ?, ?)
	`, sess.TokenHash, sess.CSRFToken, sess.ExpiresAt.UTC())
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (Session, error) {
	var sess Session
	err := s.db.QueryRowContext(ctx, `
		SELECT token_hash, csrf_token, expires_at, created_at
		FROM sessions
		WHERE token_hash = ?
	`, tokenHash).Scan(&sess.TokenHash, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("get session: %w", err)
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		_ = s.DeleteSession(ctx, tokenHash)
		return Session{}, ErrNotFound
	}
	return sess, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

func (s *Store) PruneExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at < ?", time.Now().UTC())
	return err
}

// --- Helpers ---

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(r rowScanner) (Project, error) {
	var p Project
	var tagsJSON string
	var featured, published int
	err := r.Scan(
		&p.ID, &p.Slug, &p.Title, &p.Role, &p.Timeframe, &p.Summary, &p.BodyMD,
		&p.CoverImagePath, &tagsJSON, &p.RepoURL, &p.LiveURL,
		&featured, &published, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return Project{}, err
	}
	p.Featured = featured == 1
	p.Published = published == 1
	if err := json.Unmarshal([]byte(tagsJSON), &p.Tags); err != nil {
		p.Tags = nil
	}
	return p, nil
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if strings.ToLower(strings.TrimSpace(t)) == want {
			return true
		}
	}
	return false
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
