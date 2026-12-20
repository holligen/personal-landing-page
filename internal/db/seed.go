package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type seedValue struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type seedLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

func seedIfEmpty(ctx context.Context, sqlDB *sql.DB) error {
	var count int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM profile").Scan(&count); err != nil {
		return fmt.Errorf("check profile count: %w", err)
	}
	if count > 0 {
		return nil
	}

	valuesJSON, err := json.Marshal([]seedValue{
		{
			Title:       "Clarity Over Cleverness",
			Description: "Readable systems outlive heroic abstractions. I favor explicit data flow, small interfaces, and code that a teammate can debug calmly at 2 a.m.",
		},
		{
			Title:       "End-to-End Ownership",
			Description: "From storage schemas and latency budgets to typography and deployment pipelines—shipping durable software means caring about the whole craft.",
		},
		{
			Title:       "Measured Performance",
			Description: "Speed is a product feature. I profile before optimizing, keep dependencies lean, and build hypermedia interfaces that feel instantaneous.",
		},
		{
			Title:       "Calm Operations",
			Description: "Boring, observable infrastructure beats brittle complexity. Structured telemetry, idempotent migrations, and graceful failure modes come standard.",
		},
	})
	if err != nil {
		return err
	}

	linksJSON, err := json.Marshal([]seedLink{
		{Label: "Email", URL: "mailto:elena.vance@example.com"},
		{Label: "GitHub", URL: "https://github.com/example"},
		{Label: "LinkedIn", URL: "https://linkedin.com/in/example"},
	})
	if err != nil {
		return err
	}

	bioMD := `I'm a **Staff Distributed Systems & Platform Engineer** based in Seattle, WA, focused on building resilient backend services, developer tooling, and fast, editorial-grade web software.

Over the past eight years at **Northstar Cloud Systems**, **Vanguard FinTech Labs**, and **Cascade DataWorks**, I've led architecture across high-throughput telemetry pipelines, double-entry settlement engines, and internal developer platforms.

*All profile details, sections, and case studies on this site are stored in SQLite and editable directly from the built-in ` + "`/admin`" + ` CMS.*`

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO profile (id, name, tagline, location, availability, hero_intro, bio_md, values_json, portrait_path, links_json)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, '', ?)
	`,
		"Elena Vance",
		"Staff Distributed Systems & Platform Engineer",
		"Seattle, WA · Remote",
		"Open to Principal roles & systems architecture advisory",
		"I design durable backend infrastructure, high-throughput data pipelines, and crisp hypermedia web applications—obsessing over clarity, tail latency, and long-term maintainability.",
		bioMD,
		string(valuesJSON),
		string(linksJSON),
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("insert seed profile: %w", err)
	}

	projects := []struct {
		slug      string
		title     string
		role      string
		timeframe string
		summary   string
		bodyMD    string
		tags      []string
		repoURL   string
		liveURL   string
		featured  int
		sortOrder int
	}{
		{
			slug:      "traceforge-telemetry-pipeline",
			title:     "TraceForge — High-Throughput Telemetry Pipeline",
			role:      "Lead Systems Architect",
			timeframe: "2025 – 2026",
			summary:   "Redesigned a multi-tenant OpenTelemetry ingestion tier in Go, cutting p99 ingest latency by 68% and halving cluster compute spend.",
			bodyMD: `## Overview

Our legacy telemetry ingestion tier struggled under bursty traffic, causing cascading backpressure and dropped spans across 40+ engineering teams.

## Architecture & Key Decisions

- **Zero-allocation hot path:** Replaced reflection-heavy decoding with pooled protobuf readers and bounded ring buffers.
- **Adaptive batching:** Built a shard-aware flush scheduler balancing memory pressure against downstream ClickHouse write amplification.
- **Deterministic tail sampling:** Preserved 100% of error and high-latency traces during traffic spikes while shedding routine health-check noise.

## Impact

- Reduced p99 ingest latency from **410ms to 130ms** at **1.4M spans/sec**.
- Lowered ingestion compute footprint by **52%**, saving ~$380k annually.`,
			tags:      []string{"Go", "Distributed Systems", "OpenTelemetry", "ClickHouse"},
			repoURL:   "https://github.com/example/traceforge",
			featured:  1,
			sortOrder: 1,
		},
		{
			slug:      "atelier-hypermedia-cms",
			title:     "Atelier — Zero-Node Hypermedia Publishing Engine",
			role:      "Creator & Maintainer",
			timeframe: "2025",
			summary:   "A single-binary publishing platform built with Go, templ, HTMX, and embedded SQLite—delivering sub-15ms TTFB with zero JavaScript build tooling.",
			bodyMD: `## Motivation

Modern content sites routinely ship megabytes of client-side JavaScript just to render prose and forms. Atelier explores how far **server-rendered hypermedia** can go while keeping editing workflows effortless.

## Technical Highlights

- **Single-binary deployment:** Embedded SQL migrations, compiled templates, and vanilla CSS ship inside one static Go executable.
- **Progressive enhancement:** Every route serves semantic HTML on full loads and targeted fragments on ` + "`HX-Request`" + ` transitions.
- **Self-contained durability:** SQLite in WAL mode stores both relational content and media BLOBs in one portable database file.

## Results

- **100/100** Lighthouse scores across Performance, Accessibility, and Best Practices.
- Cold container startup under **40ms** on a 256MB VM.`,
			tags:      []string{"Go", "templ", "HTMX", "SQLite", "Cloud Native"},
			repoURL:   "https://github.com/example/atelier",
			liveURL:   "https://example.com",
			featured:  1,
			sortOrder: 2,
		},
		{
			slug:      "ledgerline-settlement-engine",
			title:     "LedgerLine — Idempotent Payment Settlement Core",
			role:      "Senior Backend Engineer",
			timeframe: "2023 – 2024",
			summary:   "Auditable double-entry ledger and automated reconciliation engine processing $120M+ in monthly volume with strict serializability.",
			bodyMD: `## Challenge

Reconciling asynchronous settlement webhooks across three payment processors caused ledger drift and weekly manual interventions by finance operations.

## Solution

- Modeled every balance movement as an immutable **double-entry journal** with idempotency keys enforced at the storage layer.
- Built a continuous drift detector that flags and quarantines mismatched settlement batches within 5 minutes of arrival.
- Exposed an internal HTMX audit console for finance operations to inspect and resolve exceptions safely.

## Outcome

- Achieved **99.999% automated reconciliation** across 2.1M monthly transactions.
- Cut month-end close from 4 days to under 3 hours.`,
			tags:      []string{"Go", "PostgreSQL", "FinTech", "Architecture"},
			featured:  1,
			sortOrder: 3,
		},
		{
			slug:      "quorumkv-consensus-sandbox",
			title:     "QuorumKV — Embedded Raft Consensus & Storage Lab",
			role:      "Personal Open-Source Project",
			timeframe: "2022 – 2023",
			summary:   "Deterministic simulation harness and educational Raft key-value store supporting fault injection, network partitions, and WAL snapshotting.",
			bodyMD: `## Overview

Built a lightweight Raft consensus implementation and deterministic network simulator in Go to test leader election, log compaction, and split-brain recovery under reproducible fault schedules.

## Highlights

- Simulated asymmetric packet loss, clock skew, and disk stalls deterministically from a single PRNG seed.
- Implemented snapshot streaming and pre-vote extensions to eliminate disruptive election storms after partition heals.`,
			tags:      []string{"Go", "Distributed Systems", "Consensus", "Testing"},
			repoURL:   "https://github.com/example/quorumkv",
			featured:  0,
			sortOrder: 4,
		},
	}

	for _, p := range projects {
		tagsJSON, err := json.Marshal(p.tags)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO projects (slug, title, role, timeframe, summary, body_md, tags_json, repo_url, live_url, featured, published, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
		`, p.slug, p.title, p.role, p.timeframe, p.summary, p.bodyMD, string(tagsJSON), p.repoURL, p.liveURL, p.featured, p.sortOrder)
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert seed project %s: %w", p.slug, err)
		}
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO contact_messages (name, email, subject, message, status)
		VALUES (?, ?, ?, ?, 'unread')
	`,
		"Marcus Chen",
		"marcus.chen@example.com",
		"Principal Platform Role — Core Telemetry",
		"Hi Elena! I read your write-up on adaptive batching in TraceForge and would love to connect about a Principal Platform Engineer opening on our infrastructure team.",
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("insert seed message: %w", err)
	}

	return tx.Commit()
}
