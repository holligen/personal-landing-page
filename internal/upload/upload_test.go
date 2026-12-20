package upload_test

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/holligen/personal-landing-page/internal/upload"
)

func buildMultipartRequest(t *testing.T, field, filename string, payload []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestReadImageMetadata(t *testing.T) {
	pngBytes := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 64)...)

	req := buildMultipartRequest(t, "portrait", "headshot.png", pngBytes)
	parsed, err := upload.ReadImage(req, "portrait")
	if err != nil {
		t.Fatalf("ReadImage() error = %v", err)
	}
	if !strings.HasPrefix(parsed.PublicPath, "/uploads/") || !strings.HasSuffix(parsed.Filename, ".png") {
		t.Fatalf("unexpected upload paths: %+v", parsed)
	}
	if parsed.MIMEType != "image/png" || parsed.SizeBytes != len(pngBytes) || len(parsed.SHA256) != 64 {
		t.Fatalf("unexpected parsed metadata: mime=%q size=%d sha=%q", parsed.MIMEType, parsed.SizeBytes, parsed.SHA256)
	}
}

func TestReadPDFAndRejectInvalidTypes(t *testing.T) {
	pdfBytes := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")
	req := buildMultipartRequest(t, "resume_pdf", "resume.pdf", pdfBytes)
	parsed, err := upload.ReadPDF(req, "resume_pdf")
	if err != nil {
		t.Fatalf("ReadPDF() error = %v", err)
	}
	if !strings.HasSuffix(parsed.Filename, ".pdf") || parsed.MIMEType != "application/pdf" {
		t.Fatalf("expected PDF metadata, got %+v", parsed)
	}

	// Reject HTML disguised as PNG
	badReq := buildMultipartRequest(t, "portrait", "evil.png", []byte("<html><script>alert(1)</script></html>"))
	if _, err := upload.ReadImage(badReq, "portrait"); !errors.Is(err, upload.ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType, got %v", err)
	}

	// Reject oversized payload
	huge := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("A"), upload.MaxUploadBytes+10)...)
	hugeReq := buildMultipartRequest(t, "resume_pdf", "huge.pdf", huge)
	if _, err := upload.ReadPDF(hugeReq, "resume_pdf"); !errors.Is(err, upload.ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}
}

func TestValidFilenamePreventsTraversal(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "../site.db", "sub/file.png", `sub\file.png`, "/etc/passwd"} {
		if upload.ValidFilename(bad) {
			t.Errorf("ValidFilename(%q) unexpectedly returned true", bad)
		}
	}
	if !upload.ValidFilename("abc123.png") {
		t.Errorf("ValidFilename(abc123.png) = false, want true")
	}
}
