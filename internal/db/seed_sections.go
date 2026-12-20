package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

func seedSectionsIfEmpty(ctx context.Context, sqlDB *sql.DB) error {
	var count int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM page_sections").Scan(&count); err != nil {
		return fmt.Errorf("check page_sections count: %w", err)
	}
	if count > 0 {
		return nil
	}

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	sections := []struct {
		slug      string
		kind      string
		navLabel  string
		title     string
		subtitle  string
		enabled   int
		showInNav int
		sortOrder int
	}{
		{"hero", "hero", "Top", "Hero & Positioning", "", 1, 0, 1},
		{"impact", "impact", "Impact", "Proof at a Glance", "", 1, 0, 2},
		{"about", "about", "About", "Background & Engineering Values", "Designing calm, high-leverage infrastructure and durable web software.", 1, 1, 3},
		{"experience", "experience", "Experience", "Career & Education", "Platform architecture, financial systems engineering, and graduate computer science.", 1, 1, 4},
		{"skills", "skills", "Capabilities", "Technical Capabilities & Credentials", "Systems programming, distributed storage, cloud infrastructure, and hypermedia web craft.", 1, 1, 5},
		{"projects", "projects", "Work", "Projects & Case Studies", "Selected platform architectures, open-source tools, and engineering deep dives.", 1, 1, 6},
		{"speaking", "speaking", "Speaking", "Talks, Workshops & Community", "Conference talks, architecture workshops, and engineering community sessions.", 1, 1, 7},
		{"writing", "writing", "Writing", "Writing & Architecture Notes", "Essays and field notes on distributed systems, latency, and simplicity.", 1, 1, 8},
		{"testimonials", "testimonials", "Endorsements", "Colleague & Leadership Endorsements", "Kind words from teammates, engineering leaders, and collaborators.", 0, 1, 9},
		{"contact", "contact", "Contact", "Start a Conversation", "Reach out regarding principal engineering roles, advisory work, or speaking invitations.", 1, 1, 10},
	}

	for _, s := range sections {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO page_sections (slug, kind, nav_label, title, subtitle, body_md, enabled, show_in_nav, sort_order)
			VALUES (?, ?, ?, ?, ?, '', ?, ?, ?)
		`, s.slug, s.kind, s.navLabel, s.title, s.subtitle, s.enabled, s.showInNav, s.sortOrder)
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert section %s: %w", s.slug, err)
		}
	}

	metrics := []struct {
		value     string
		label     string
		detail    string
		sortOrder int
	}{
		{"1.4M/s", "Peak Spans Ingested", "Sustained telemetry throughput at sub-130ms p99 latency", 1},
		{"52%", "Cloud Spend Reduction", "Achieved via zero-allocation pooling and adaptive batching", 2},
		{"99.999%", "Automated Reconciliation", "Across 2.1M monthly double-entry settlement transactions", 3},
		{"<15ms", "Median Server TTFB", "Single-binary Go, templ, HTMX, and embedded SQLite", 4},
	}
	for _, m := range metrics {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO impact_metrics (value, label, detail, sort_order) VALUES (?, ?, ?, ?)
		`, m.value, m.label, m.detail, m.sortOrder); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	timeline := []struct {
		category     string
		title        string
		organization string
		location     string
		timeframe    string
		highlightsMD string
		sortOrder    int
	}{
		{
			category:     "experience",
			title:        "Staff Platform Engineer",
			organization: "Northstar Cloud Systems",
			location:     "Seattle, WA · Remote",
			timeframe:    "2024 – Present",
			highlightsMD: `- Led the architecture of **TraceForge**, cutting multi-tenant OpenTelemetry p99 ingestion latency by **68%** while halving compute costs.
- Standardized service reliability templates, structured SLO alerting, and zero-downtime schema migration tooling across 14 backend teams.
- Mentored senior engineers on Go memory profiling, lock-contention analysis, and incident postmortems.`,
			sortOrder: 1,
		},
		{
			category:     "experience",
			title:        "Senior Backend Engineer",
			organization: "Vanguard FinTech Labs",
			location:     "Portland, OR",
			timeframe:    "2021 – 2024",
			highlightsMD: `- Designed and shipped **LedgerLine**, an auditable double-entry settlement engine handling **$120M+ in monthly payment volume**.
- Built automated processor drift detection and an internal HTMX reconciliation console that shortened month-end close from 4 days to 3 hours.`,
			sortOrder: 2,
		},
		{
			category:     "experience",
			title:        "Software Engineer",
			organization: "Cascade DataWorks",
			location:     "Seattle, WA",
			timeframe:    "2019 – 2021",
			highlightsMD: `- Built streaming ETL connectors and schema validation services in Go and Python processing 400GB/day of customer event data.
- Automated multi-region staging deployments with Docker, Terraform, and GitLab CI.`,
			sortOrder: 3,
		},
		{
			category:     "education",
			title:        "M.S. in Computer Science",
			organization: "University of Washington",
			location:     "Seattle, WA",
			timeframe:    "2017 – 2019",
			highlightsMD: "Focus in distributed systems, storage engines, and fault-tolerant consensus protocols.",
			sortOrder:    4,
		},
		{
			category:     "education",
			title:        "B.S. in Computer Engineering",
			organization: "Oregon State University",
			location:     "Corvallis, OR",
			timeframe:    "2013 – 2017",
			highlightsMD: "Graduated with honors; coursework in computer architecture, operating systems, and embedded networks.",
			sortOrder:    5,
		},
	}
	for _, t := range timeline {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO timeline_items (category, title, organization, location, timeframe, highlights_md, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, t.category, t.title, t.organization, t.location, t.timeframe, t.highlightsMD, t.sortOrder); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	skillGroups := []struct {
		name   string
		skills []string
	}{
		{"Systems & Backend", []string{"Go", "Rust", "Python", "SQL", "gRPC", "Protobuf"}},
		{"Web & Hypermedia", []string{"HTMX", "templ", "TypeScript", "HTML5", "CSS3"}},
		{"Cloud & Infrastructure", []string{"Kubernetes", "Docker", "Linux", "Terraform", "Kafka"}},
		{"Storage & Observability", []string{"SQLite", "PostgreSQL", "ClickHouse", "OpenTelemetry", "Prometheus"}},
	}
	for idx, sg := range skillGroups {
		b, _ := json.Marshal(sg.skills)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO skill_groups (name, skills_json, sort_order) VALUES (?, ?, ?)
		`, sg.name, string(b), idx+1); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	creds := []struct {
		title     string
		issuer    string
		timeframe string
		url       string
		sortOrder int
	}{
		{"Certified Kubernetes Application Developer (CKAD)", "Cloud Native Computing Foundation", "Active", "", 1},
		{"M.S. in Computer Science", "University of Washington", "2019", "", 2},
		{"B.S. in Computer Engineering", "Oregon State University", "2017", "", 3},
	}
	for _, c := range creds {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO credentials (title, issuer, timeframe, url, sort_order) VALUES (?, ?, ?, ?, ?)
		`, c.title, c.issuer, c.timeframe, c.url, c.sortOrder); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	speaking := []struct {
		title        string
		organization string
		badge        string
		location     string
		timeframe    string
		summary      string
		sortOrder    int
	}{
		{
			title:        "Zero-Allocation Go on the Telemetry Hot Path",
			organization: "GopherCon Northwest",
			badge:        "Conference Talk",
			location:     "Seattle, WA",
			timeframe:    "2025",
			summary:      "Practical techniques for eliminating GC pressure in high-throughput protobuf ingestion services using pooled buffers and escape-analysis discipline.",
			sortOrder:    1,
		},
		{
			title:        "Hypermedia Architecture Without Frontend Bloat",
			organization: "Systems Craft Symposium",
			badge:        "Featured Session",
			location:     "San Francisco, CA",
			timeframe:    "2025",
			summary:      "Building sub-15ms server-rendered applications with Go, templ, HTMX, and embedded SQLite.",
			sortOrder:    2,
		},
		{
			title:        "Designing Idempotent Double-Entry Ledgers",
			organization: "Pacific Distributed Systems Meetup",
			badge:        "Workshop",
			location:     "Portland, OR",
			timeframe:    "2024",
			summary:      "Hands-on workshop covering serializable transactions, idempotency keys, and automated drift detection in payment settlement pipelines.",
			sortOrder:    3,
		},
	}
	for _, sp := range speaking {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO speaking_items (title, organization, badge, location, timeframe, summary, url, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, '', ?)
		`, sp.title, sp.organization, sp.badge, sp.location, sp.timeframe, sp.summary, sp.sortOrder); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	writing := []struct {
		slug          string
		title         string
		category      string
		publishedDate string
		summary       string
		bodyMD        string
		sortOrder     int
	}{
		{
			slug:          "adaptive-batching-backpressure-go",
			title:         "Adaptive Batching and Backpressure in Go Ingestion Pipelines",
			category:      "Systems Engineering",
			publishedDate: "October 2025",
			summary:       "How shard-aware flush scheduling balances memory bounds against columnar storage write amplification during traffic spikes.",
			bodyMD: `## The Batching Tradeoff

Static batch sizes force an uncomfortable compromise: small batches inflate downstream write amplification, while large batches increase tail latency and OOM risk when upstream traffic surges.

## Dynamic Flush Triggers

- **Dual watermarks:** Trigger flushes on whichever threshold arrives first—byte budget, item count, or max linger duration.
- **Downstream latency feedback:** Gently widen batch windows within memory caps when storage commit latency rises, turning bursty writes into sequential I/O.
- **Explicit backpressure:** Propagate bounded channel pressure to callers early rather than queueing unbounded slices in heap memory.`,
			sortOrder: 1,
		},
		{
			slug:          "single-binary-sqlite-web-apps",
			title:         "Why Single-Binary Go + SQLite Is Enough for Most Web Software",
			category:      "Architecture Note",
			publishedDate: "March 2026",
			summary:       "Eliminating network hops, asset pipelines, and operational sprawl with WAL-mode SQLite and server-rendered hypermedia.",
			bodyMD: `## Rediscovering In-Process Data

When your database lives in the same address space as your HTTP handlers, N+1 query latency collapses from tens of milliseconds over TCP to microseconds in memory.

## Operational Calm

- **One artifact:** Compiling templates, migrations, and CSS into a single zero-CGO Go binary removes entire classes of deployment drift.
- **Self-contained state:** Storing content and small media BLOBs together in ` + "`site.db`" + ` turns backups and Litestream replication into a single file stream.`,
			sortOrder: 2,
		},
	}
	for _, w := range writing {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO writing_posts (slug, title, category, published_date, summary, body_md, external_url, published, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, '', 1, ?)
		`, w.slug, w.title, w.category, w.publishedDate, w.summary, w.bodyMD, w.sortOrder); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	// Seeded with one sample placeholder endorsement while the Testimonials section itself
	// defaults to Hidden (enabled = 0) until real quotes are added in /admin.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO testimonials (quote, author_name, author_role, sort_order)
		VALUES (?, ?, ?, 1)
	`,
		"Elena brings rare clarity to gnarly distributed systems problems—she turned our most fragile ingestion tier into the calmest service in production.",
		"Devon Brooks",
		"VP of Infrastructure · Northstar Cloud Systems",
	); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}
