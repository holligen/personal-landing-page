package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func (s *Store) SaveUpload(ctx context.Context, u UploadedFile) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO uploads (filename, mime_type, data, size_bytes, sha256)
		VALUES (?, ?, ?, ?, ?)
	`, u.Filename, u.MIMEType, u.Data, u.SizeBytes, u.SHA256)
	if err != nil {
		return fmt.Errorf("save upload blob: %w", err)
	}
	return nil
}

func (s *Store) GetUpload(ctx context.Context, filename string) (UploadedFile, error) {
	var u UploadedFile
	err := s.db.QueryRowContext(ctx, `
		SELECT filename, mime_type, data, size_bytes, sha256, created_at
		FROM uploads
		WHERE filename = ?
	`, filename).Scan(&u.Filename, &u.MIMEType, &u.Data, &u.SizeBytes, &u.SHA256, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return UploadedFile{}, ErrNotFound
	}
	if err != nil {
		return UploadedFile{}, fmt.Errorf("get upload blob: %w", err)
	}
	return u, nil
}

func (s *Store) DeleteUploadByPath(ctx context.Context, publicPath string) error {
	if !strings.HasPrefix(publicPath, "/uploads/") {
		return nil
	}
	name := strings.TrimPrefix(publicPath, "/uploads/")
	if name == "" || strings.ContainsAny(name, `/\`) {
		return nil
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM uploads WHERE filename = ?", name)
	return err
}
