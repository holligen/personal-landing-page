package handler_test

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/holligen/personal-landing-page/internal/auth"
	"github.com/holligen/personal-landing-page/internal/db"
	"github.com/holligen/personal-landing-page/internal/handler"
	"github.com/holligen/personal-landing-page/internal/store"
)

func setupTestServer(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	sqlDB, err := db.OpenInMemory(context.Background())
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	st := store.New(sqlDB)
	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	authMgr := auth.NewManager(st, "admin", hash, false)
	h := handler.New(st, authMgr)
	return h.Routes(), st
}

func TestHomeFullPageHTMXTitleAndCSP(t *testing.T) {
	srv, _ := setupTestServer(t)

	// Full page request
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("missing strict script-src 'self' CSP header: %q", csp)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<!doctype html>") && !strings.Contains(body, "<!DOCTYPE html>") {
		t.Errorf("full page response missing doctype")
	}
	if !strings.Contains(body, "Elena Vance") {
		t.Errorf("full page missing seeded profile name")
	}
	// Verify newly seeded sections (Impact, Experience, Skills, Speaking, Writing) render,
	// while Testimonials defaults to hidden.
	for _, want := range []string{
		"1.4M/s",
		"Career &amp; Education",
		"Certified Kubernetes Application Developer (CKAD)",
		"Zero-Allocation Go on the Telemetry Hot Path",
		"Adaptive Batching and Backpressure in Go Ingestion Pipelines",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("full page missing expected section content %q", want)
		}
	}
	if strings.Contains(body, "Devon Brooks") {
		t.Errorf("disabled testimonials section should not render on public home page")
	}
	// Tag with space ("Cloud Native") must be URL-encoded in query strings
	if !strings.Contains(body, "tag=Cloud+Native") {
		t.Errorf("expected URL-encoded tag query param tag=Cloud+Native")
	}

	// HTMX partial request includes <title> for document.title sync, without <html>
	hxReq := httptest.NewRequest(http.MethodGet, "/", nil)
	hxReq.Header.Set("HX-Request", "true")
	hxRec := httptest.NewRecorder()
	srv.ServeHTTP(hxRec, hxReq)

	if hxRec.Code != http.StatusOK {
		t.Fatalf("HX GET / status = %d, want 200", hxRec.Code)
	}
	hxBody := hxRec.Body.String()
	if strings.Contains(hxBody, "<html") {
		t.Errorf("HTMX partial should not include full HTML document wrapper")
	}
	if !strings.Contains(hxBody, "<title>Elena Vance") {
		t.Errorf("HTMX partial should include <title> element for browser tab sync")
	}
}

func TestFeaturedFilterHealthzStaticCacheAndBranded404(t *testing.T) {
	srv, _ := setupTestServer(t)

	// Featured-only HTMX filter
	fReq := httptest.NewRequest(http.MethodGet, "/projects?featured=1", nil)
	fReq.Header.Set("HX-Request", "true")
	fRec := httptest.NewRecorder()
	srv.ServeHTTP(fRec, fReq)
	if fRec.Code != http.StatusOK {
		t.Fatalf("GET /projects?featured=1 = %d, want 200", fRec.Code)
	}
	if strings.Contains(fRec.Body.String(), "QuorumKV") {
		t.Errorf("non-featured project should not appear when featured=1")
	}

	// Healthcheck
	hReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	hRec := httptest.NewRecorder()
	srv.ServeHTTP(hRec, hReq)
	if hRec.Code != http.StatusOK || !strings.Contains(hRec.Body.String(), `"status":"ok"`) {
		t.Fatalf("GET /healthz = %d %s", hRec.Code, hRec.Body.String())
	}

	// Versioned static asset gets immutable Cache-Control
	sReq := httptest.NewRequest(http.MethodGet, "/static/css/site.css?v=abc123", nil)
	sRec := httptest.NewRecorder()
	srv.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK || !strings.Contains(sRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable Cache-Control on versioned static asset, got %d %q", sRec.Code, sRec.Header().Get("Cache-Control"))
	}

	// Branded 404 on unknown route
	nfReq := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	nfRec := httptest.NewRecorder()
	srv.ServeHTTP(nfRec, nfReq)
	if nfRec.Code != http.StatusNotFound || !strings.Contains(nfRec.Body.String(), "Page not found") {
		t.Fatalf("expected branded 404 page, got %d", nfRec.Code)
	}
}

func TestProjectDetailContactRateLimitIgnoreSpoofedXFF(t *testing.T) {
	srv, st := setupTestServer(t)

	// Case study detail
	req := httptest.NewRequest(http.MethodGet, "/projects/traceforge-telemetry-pipeline", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "TraceForge") {
		t.Fatalf("GET project detail = %d", rec.Code)
	}

	// Submit 6 contact requests from same RemoteAddr with different spoofed X-Forwarded-For headers.
	// Since TRUST_PROXY defaults to false, the 6th request must be rate-limited!
	form := url.Values{
		"name":    {"Taylor"},
		"email":   {"taylor@example.com"},
		"subject": {"Role"},
		"message": {"Hello!"},
	}
	for i := 0; i < 5; i++ {
		cReq := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(form.Encode()))
		cReq.RemoteAddr = "203.0.113.10:12345"
		cReq.Header.Set("X-Forwarded-For", "198.51.100."+string(rune('1'+i)))
		cReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		cReq.Header.Set("HX-Request", "true")
		cRec := httptest.NewRecorder()
		srv.ServeHTTP(cRec, cReq)
		if !strings.Contains(cRec.Body.String(), "Message received") {
			t.Fatalf("submission %d failed unexpectedly", i+1)
		}
	}

	sixthReq := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(form.Encode()))
	sixthReq.RemoteAddr = "203.0.113.10:12345"
	sixthReq.Header.Set("X-Forwarded-For", "192.0.2.99")
	sixthReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	sixthReq.Header.Set("HX-Request", "true")
	sixthRec := httptest.NewRecorder()
	srv.ServeHTTP(sixthRec, sixthReq)
	if !strings.Contains(sixthRec.Body.String(), "Too many submissions") {
		t.Fatalf("expected 6th submission with spoofed XFF to be rate-limited, got: %s", sixthRec.Body.String())
	}

	msgs, err := st.ListContactMessages(context.Background(), "unread")
	if err != nil || len(msgs) != 6 { // 1 seed + 5 accepted
		t.Fatalf("expected 6 unread messages, got %d (err=%v)", len(msgs), err)
	}
}

var csrfExtractRe = regexp.MustCompile(`name="csrf_token" value="([a-f0-9]+)"`)

func TestAdminAuthOOBInboxResumePDFAndOrphanCleanup(t *testing.T) {
	srv, st := setupTestServer(t)

	// Login
	form := url.Values{"username": {"admin"}, "password": {"secret123"}}
	loginReq := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginRec := httptest.NewRecorder()
	srv.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/login = %d, want 303", loginRec.Code)
	}
	sessionCookie := loginRec.Result().Cookies()[0]

	// Load inbox & extract CSRF token
	inboxReq := httptest.NewRequest(http.MethodGet, "/admin/messages", nil)
	inboxReq.AddCookie(sessionCookie)
	inboxRec := httptest.NewRecorder()
	srv.ServeHTTP(inboxRec, inboxReq)
	if inboxRec.Code != http.StatusOK || !strings.Contains(inboxRec.Body.String(), "Marcus Chen") {
		t.Fatalf("GET /admin/messages failed: %d", inboxRec.Code)
	}
	m := csrfExtractRe.FindStringSubmatch(inboxRec.Body.String())
	if len(m) != 2 {
		t.Fatalf("could not extract csrf_token from admin page")
	}
	csrf := m[1]

	// Mark message #1 read while filtering by unread -> returns OOB nav badge + empty unread view
	markReq := httptest.NewRequest(http.MethodPost, "/admin/messages/1/status?status=read&filter=unread", nil)
	markReq.AddCookie(sessionCookie)
	markReq.Header.Set("X-CSRF-Token", csrf)
	markReq.Header.Set("HX-Request", "true")
	markRec := httptest.NewRecorder()
	srv.ServeHTTP(markRec, markReq)
	if markRec.Code != http.StatusOK {
		t.Fatalf("mark read status = %d", markRec.Code)
	}
	markBody := markRec.Body.String()
	if !strings.Contains(markBody, `hx-swap-oob="true"`) || !strings.Contains(markBody, "Unread (0)") {
		t.Errorf("expected OOB nav badge and Unread (0) in response:\n%s", markBody)
	}

	// Upload Resume PDF + Portrait PNG into SQLite BLOB table via /admin/profile
	pngBytes := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 64)...)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("csrf_token", csrf)
	_ = mw.WriteField("name", "Elena Vance")
	_ = mw.WriteField("tagline", "Staff Distributed Systems Engineer")
	_ = mw.WriteField("hero_intro", "Building resilient backend and cloud systems.")
	_ = mw.WriteField("links_text", "Email | mailto:elena.vance@example.com")
	pfw, _ := mw.CreateFormFile("portrait", "portrait.png")
	_, _ = pfw.Write(pngBytes)
	fw, _ := mw.CreateFormFile("resume_pdf", "resume.pdf")
	_, _ = fw.Write([]byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"))
	_ = mw.Close()

	profReq := httptest.NewRequest(http.MethodPost, "/admin/profile", &body)
	profReq.AddCookie(sessionCookie)
	profReq.Header.Set("Content-Type", mw.FormDataContentType())
	profRec := httptest.NewRecorder()
	srv.ServeHTTP(profRec, profReq)
	if profRec.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/profile = %d, body: %s", profRec.Code, profRec.Body.String())
	}

	prof, err := st.GetProfile(context.Background())
	if err != nil || prof.PortraitPath == "" || prof.ResumePath == "" {
		t.Fatalf("expected portrait and resume paths in profile, got %+v (err=%v)", prof, err)
	}

	// GET /uploads/<portrait> serves from SQLite BLOB with ETag + 304 support
	imgReq := httptest.NewRequest(http.MethodGet, prof.PortraitPath, nil)
	imgRec := httptest.NewRecorder()
	srv.ServeHTTP(imgRec, imgReq)
	if imgRec.Code != http.StatusOK || imgRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET portrait = %d %q", imgRec.Code, imgRec.Header().Get("Content-Type"))
	}
	etag := imgRec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag header on SQLite BLOB upload response")
	}
	condReq := httptest.NewRequest(http.MethodGet, prof.PortraitPath, nil)
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	srv.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("GET portrait with If-None-Match = %d, want 304", condRec.Code)
	}

	// GET /resume.pdf serves 200 application/pdf from SQLite BLOB
	resReq := httptest.NewRequest(http.MethodGet, "/resume.pdf", nil)
	resRec := httptest.NewRecorder()
	srv.ServeHTTP(resRec, resReq)
	if resRec.Code != http.StatusOK || resRec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("GET /resume.pdf = %d %q", resRec.Code, resRec.Header().Get("Content-Type"))
	}

	resumeFilename := strings.TrimPrefix(prof.ResumePath, "/uploads/")
	portraitFilename := strings.TrimPrefix(prof.PortraitPath, "/uploads/")

	// Remove both via remove_resume=1 and remove_portrait=1 and verify BLOB rows are deleted from SQLite
	var remBody bytes.Buffer
	mw2 := multipart.NewWriter(&remBody)
	_ = mw2.WriteField("csrf_token", csrf)
	_ = mw2.WriteField("name", "Elena Vance")
	_ = mw2.WriteField("tagline", "Staff Distributed Systems Engineer")
	_ = mw2.WriteField("hero_intro", "Building resilient backend and cloud systems.")
	_ = mw2.WriteField("remove_resume", "1")
	_ = mw2.WriteField("remove_portrait", "1")
	_ = mw2.Close()

	remReq := httptest.NewRequest(http.MethodPost, "/admin/profile", &remBody)
	remReq.AddCookie(sessionCookie)
	remReq.Header.Set("Content-Type", mw2.FormDataContentType())
	remRec := httptest.NewRecorder()
	srv.ServeHTTP(remRec, remReq)
	if remRec.Code != http.StatusSeeOther {
		t.Fatalf("remove uploads POST = %d", remRec.Code)
	}
	if _, err := st.GetUpload(context.Background(), resumeFilename); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected orphaned resume BLOB to be deleted from SQLite, got err=%v", err)
	}
	if _, err := st.GetUpload(context.Background(), portraitFilename); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected orphaned portrait BLOB to be deleted from SQLite, got err=%v", err)
	}
}

func TestConfigurableSectionsReorderToggleCustomAndWriting(t *testing.T) {
	srv, st := setupTestServer(t)

	// Public /writing/{slug} works for both full page and HTMX partial
	wReq := httptest.NewRequest(http.MethodGet, "/writing/adaptive-batching-backpressure-go", nil)
	wRec := httptest.NewRecorder()
	srv.ServeHTTP(wRec, wReq)
	if wRec.Code != http.StatusOK || !strings.Contains(wRec.Body.String(), "Dual watermarks") {
		t.Fatalf("GET /writing/{slug} = %d", wRec.Code)
	}

	// Authenticate as admin
	loginForm := url.Values{"username": {"admin"}, "password": {"secret123"}}
	loginReq := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(loginForm.Encode()))
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginRec := httptest.NewRecorder()
	srv.ServeHTTP(loginRec, loginReq)
	sessionCookie := loginRec.Result().Cookies()[0]

	secPageReq := httptest.NewRequest(http.MethodGet, "/admin/sections", nil)
	secPageReq.AddCookie(sessionCookie)
	secPageRec := httptest.NewRecorder()
	srv.ServeHTTP(secPageRec, secPageReq)
	if secPageRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/sections = %d", secPageRec.Code)
	}
	secBody := secPageRec.Body.String()
	// Admin top nav should only include Inbox, Page Sections, and Profile
	if strings.Contains(secBody, `<a href="/admin/projects" class=`) || strings.Contains(secBody, `<a href="/admin/writing" class=`) {
		t.Fatalf("Projects and Writing should not appear in the top admin navbar")
	}
	if !strings.Contains(secBody, `href="/admin/profile"`) {
		t.Fatalf("Profile should remain in the top admin navbar")
	}
	csrf := csrfExtractRe.FindStringSubmatch(secBody)[1]

	// 1. Create a Custom Markdown section
	customForm := url.Values{
		"csrf_token":  {csrf},
		"nav_label":   {"Open Source"},
		"title":       {"Open Source Contributions"},
		"slug":        {"open-source"},
		"subtitle":    {"Libraries and community tooling"},
		"body_md":     {"Check out **hypermedia-kit** on GitHub."},
		"enabled":     {"1"},
		"show_in_nav": {"1"},
	}
	createReq := httptest.NewRequest(http.MethodPost, "/admin/sections", strings.NewReader(customForm.Encode()))
	createReq.AddCookie(sessionCookie)
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusSeeOther {
		t.Fatalf("create custom section = %d, body: %s", createRec.Code, createRec.Body.String())
	}

	// Verify custom section & auto-generated navbar link appear on home page
	homeRec := httptest.NewRecorder()
	srv.ServeHTTP(homeRec, httptest.NewRequest(http.MethodGet, "/", nil))
	homeHTML := homeRec.Body.String()
	if !strings.Contains(homeHTML, `<a href="/#open-source">Open Source</a>`) {
		t.Fatalf("expected auto-generated navbar link for Open Source")
	}
	if !strings.Contains(homeHTML, "<strong>hypermedia-kit</strong>") {
		t.Fatalf("expected rendered Markdown body for custom section")
	}

	// 2. Reorder sections (place custom section ahead of About) via drag-and-drop endpoint
	allSecs, err := st.ListPageSections(context.Background(), false)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	var customID, aboutID int64
	var otherIDs []string
	for _, s := range allSecs {
		if s.Slug == "open-source" {
			customID = s.ID
		} else if s.Slug == "about" {
			aboutID = s.ID
		} else {
			otherIDs = append(otherIDs, url.QueryEscape(strings.TrimSpace(string(rune(s.ID)))))
		}
	}
	_ = otherIDs

	// Build explicit order putting open-source right before about
	var ordered []string
	for _, s := range allSecs {
		if s.ID == customID {
			continue
		}
		if s.ID == aboutID {
			ordered = append(ordered, strconvItoa(customID))
		}
		ordered = append(ordered, strconvItoa(s.ID))
	}
	reorderForm := url.Values{"order": {strings.Join(ordered, ",")}}
	reorderReq := httptest.NewRequest(http.MethodPost, "/admin/sections/reorder", strings.NewReader(reorderForm.Encode()))
	reorderReq.AddCookie(sessionCookie)
	reorderReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reorderReq.Header.Set("X-CSRF-Token", csrf)
	reorderReq.Header.Set("HX-Request", "true")
	reorderRec := httptest.NewRecorder()
	srv.ServeHTTP(reorderRec, reorderReq)
	if reorderRec.Code != http.StatusOK {
		t.Fatalf("POST /admin/sections/reorder = %d", reorderRec.Code)
	}

	homeRec2 := httptest.NewRecorder()
	srv.ServeHTTP(homeRec2, httptest.NewRequest(http.MethodGet, "/", nil))
	html2 := homeRec2.Body.String()
	if strings.Index(html2, `href="/#open-source"`) > strings.Index(html2, `href="/#about"`) {
		t.Fatalf("expected Open Source navbar link to appear before About after reorder")
	}
	if strings.Index(html2, `id="open-source"`) > strings.Index(html2, `id="about"`) {
		t.Fatalf("expected #open-source section to render before #about after reorder")
	}

	// 3. Hide the custom section via toggle endpoint
	toggleReq := httptest.NewRequest(http.MethodPost, "/admin/sections/"+strconvItoa(customID)+"/toggle", nil)
	toggleReq.AddCookie(sessionCookie)
	toggleReq.Header.Set("X-CSRF-Token", csrf)
	toggleReq.Header.Set("HX-Request", "true")
	toggleRec := httptest.NewRecorder()
	srv.ServeHTTP(toggleRec, toggleReq)
	if toggleRec.Code != http.StatusOK {
		t.Fatalf("toggle section = %d", toggleRec.Code)
	}

	homeRec3 := httptest.NewRecorder()
	srv.ServeHTTP(homeRec3, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(homeRec3.Body.String(), "hypermedia-kit") {
		t.Fatalf("hidden section should not render on home page")
	}

	// 4. Attempting to delete built-in 'about' section leaves it intact
	delBuiltin := httptest.NewRequest(http.MethodDelete, "/admin/sections/"+strconvItoa(aboutID), nil)
	delBuiltin.AddCookie(sessionCookie)
	delBuiltin.Header.Set("X-CSRF-Token", csrf)
	srv.ServeHTTP(httptest.NewRecorder(), delBuiltin)
	if _, err := st.GetPageSectionByID(context.Background(), aboutID); err != nil {
		t.Fatalf("built-in section should never be deleted: %v", err)
	}

	// 5. Reorder projects & timeline entries via click-and-drag endpoints and verify public order flips
	projs, err := st.ListProjects(context.Background(), false, "")
	if err != nil || len(projs) < 2 {
		t.Fatalf("list projects: %v", err)
	}
	// Move last project (Computer Vision IR...) ahead of first project (Firmware Upgrade...)
	lastProj := projs[len(projs)-1]
	firstProj := projs[0]
	var projOrder []string
	projOrder = append(projOrder, strconvItoa(lastProj.ID))
	for _, p := range projs[:len(projs)-1] {
		projOrder = append(projOrder, strconvItoa(p.ID))
	}
	pReorderReq := httptest.NewRequest(http.MethodPost, "/admin/projects/reorder", strings.NewReader(url.Values{"order": {strings.Join(projOrder, ",")}}.Encode()))
	pReorderReq.AddCookie(sessionCookie)
	pReorderReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	pReorderReq.Header.Set("X-CSRF-Token", csrf)
	pReorderReq.Header.Set("HX-Request", "true")
	pReorderRec := httptest.NewRecorder()
	srv.ServeHTTP(pReorderRec, pReorderReq)
	if pReorderRec.Code != http.StatusOK {
		t.Fatalf("POST /admin/projects/reorder = %d", pReorderRec.Code)
	}

	homeRec4 := httptest.NewRecorder()
	srv.ServeHTTP(homeRec4, httptest.NewRequest(http.MethodGet, "/", nil))
	html4 := homeRec4.Body.String()
	if strings.Index(html4, lastProj.Title) > strings.Index(html4, firstProj.Title) {
		t.Fatalf("expected reordered project %q to render before %q on home page", lastProj.Title, firstProj.Title)
	}
}

func strconvItoa(n int64) string {
	var buf [20]byte
	i := len(buf)
	for n >= 10 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	i--
	buf[i] = byte('0' + n)
	return string(buf[i:])
}
