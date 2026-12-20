package static

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"sync"
)

//go:embed css js img
var Assets embed.FS

// Version returns a short deterministic hash of the embedded static assets
// for cache-busting query strings (?v=...).
var Version = sync.OnceValue(func() string {
	h := sha256.New()
	_ = fs.WalkDir(Assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		h.Write([]byte(path))
		if b, readErr := Assets.ReadFile(path); readErr == nil {
			h.Write(b)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:10]
})
