package upload

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

const MaxUploadBytes = 5 << 20 // 5 MB

var (
	ErrNoFile          = errors.New("no file uploaded")
	ErrFileTooLarge    = errors.New("file exceeds 5MB limit")
	ErrUnsupportedType = errors.New("only JPEG, PNG, and WebP images are allowed")
	ErrUnsupportedPDF  = errors.New("only PDF documents are allowed")
)

var allowedImageMIME = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

var allowedPDFMIME = map[string]string{
	"application/pdf": ".pdf",
}

// ParsedUpload holds a validated, MIME-sniffed upload ready for SQLite BLOB persistence.
type ParsedUpload struct {
	Filename   string
	PublicPath string
	MIMEType   string
	Data       []byte
	SizeBytes  int
	SHA256     string
}

// ReadImage validates and reads an uploaded image from a multipart form field.
func ReadImage(r *http.Request, fieldName string) (ParsedUpload, error) {
	return readValidatedFile(r, fieldName, allowedImageMIME, ErrUnsupportedType)
}

// ReadPDF validates and reads an uploaded PDF document from a multipart form field.
func ReadPDF(r *http.Request, fieldName string) (ParsedUpload, error) {
	return readValidatedFile(r, fieldName, allowedPDFMIME, ErrUnsupportedPDF)
}

func readValidatedFile(r *http.Request, fieldName string, allowed map[string]string, typeErr error) (ParsedUpload, error) {
	file, header, err := r.FormFile(fieldName)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return ParsedUpload{}, ErrNoFile
		}
		return ParsedUpload{}, fmt.Errorf("read upload field: %w", err)
	}
	defer file.Close()

	if header.Size > MaxUploadBytes {
		return ParsedUpload{}, ErrFileTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(file, MaxUploadBytes+1))
	if err != nil {
		return ParsedUpload{}, fmt.Errorf("read upload bytes: %w", err)
	}
	if len(data) == 0 {
		return ParsedUpload{}, ErrNoFile
	}
	if len(data) > MaxUploadBytes {
		return ParsedUpload{}, ErrFileTooLarge
	}

	mimeType := http.DetectContentType(data)
	ext, ok := allowed[mimeType]
	if !ok {
		return ParsedUpload{}, typeErr
	}

	var rnd [16]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return ParsedUpload{}, fmt.Errorf("generate filename: %w", err)
	}
	filename := hex.EncodeToString(rnd[:]) + ext
	sum := sha256.Sum256(data)

	return ParsedUpload{
		Filename:   filename,
		PublicPath: "/uploads/" + filename,
		MIMEType:   mimeType,
		Data:       data,
		SizeBytes:  len(data),
		SHA256:     hex.EncodeToString(sum[:]),
	}, nil
}

// ValidFilename ensures a requested upload key is a flat, safe filename without path separators.
func ValidFilename(requested string) bool {
	if requested == "" || strings.ContainsAny(requested, `/\`) {
		return false
	}
	clean := filepath.Base(requested)
	return clean != "." && clean != ".." && clean != "" && clean == requested
}
