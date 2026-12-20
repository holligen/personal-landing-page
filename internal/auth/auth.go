package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/holligen/personal-landing-page/internal/store"
)

const (
	sessionCookieName = "admin_session"
	sessionTTL        = 24 * time.Hour * 7
	maxAdminBodyBytes = 12 << 20 // 12 MB total request cap (covers portrait + resume PDF + fields)
	maxPasswordBytes  = 1024

	// OWASP-aligned Argon2id parameters (64 MiB memory, 3 iterations, 2 lanes).
	argonMemory      uint32 = 64 * 1024
	argonIterations  uint32 = 3
	argonParallelism uint8  = 2
	argonSaltLen            = 16
	argonKeyLen      uint32 = 32
)

type ctxKey string

const sessionCtxKey ctxKey = "admin_session"

var ErrInvalidCredentials = errors.New("invalid username or password")

type Manager struct {
	store        *store.Store
	adminUser    string
	passwordHash string
	secureCookie bool
}

func NewManager(st *store.Store, adminUser, passwordHash string, secureCookie bool) *Manager {
	return &Manager{
		store:        st,
		adminUser:    adminUser,
		passwordHash: passwordHash,
		secureCookie: secureCookie,
	}
}

// HashPassword derives an Argon2id key and encodes it in standard PHC string format:
// $argon2id$v=19$m=65536,t=3,p=2$<base64-salt>$<base64-hash>
func HashPassword(plain string) (string, error) {
	if len(plain) > maxPasswordBytes {
		return "", errors.New("password exceeds maximum length of 1024 bytes")
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(plain), salt, argonIterations, argonMemory, argonParallelism, argonKeyLen)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Key := base64.RawStdEncoding.EncodeToString(key)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonIterations, argonParallelism, b64Salt, b64Key,
	), nil
}

// VerifyPassword validates a plaintext password against a PHC-encoded Argon2id hash.
func VerifyPassword(encodedHash, plain string) bool {
	if len(plain) > maxPasswordBytes {
		return false
	}
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}

	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false
	}
	// Sanity-bound parsed KDF parameters against malformed config values.
	if memory < 8*1024 || memory > 512*1024 || iterations < 1 || iterations > 32 || parallelism < 1 || parallelism > 16 {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false
	}
	expectedKey, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedKey) < 16 {
		return false
	}

	derivedKey := argon2.IDKey([]byte(plain), salt, iterations, memory, parallelism, uint32(len(expectedKey)))
	return subtle.ConstantTimeCompare(derivedKey, expectedKey) == 1
}

func (m *Manager) Authenticate(username, password string) bool {
	if m.adminUser == "" || m.passwordHash == "" {
		return false
	}
	uHash := sha256.Sum256([]byte(username))
	wantUHash := sha256.Sum256([]byte(m.adminUser))
	userMatch := subtle.ConstantTimeCompare(uHash[:], wantUHash[:]) == 1
	passMatch := VerifyPassword(m.passwordHash, password)
	return userMatch && passMatch
}

func (m *Manager) Login(ctx context.Context, w http.ResponseWriter, username, password string) error {
	if !m.Authenticate(username, password) {
		return ErrInvalidCredentials
	}

	rawToken, err := randomHex(32)
	if err != nil {
		return err
	}
	csrfToken, err := randomHex(32)
	if err != nil {
		return err
	}

	expiresAt := time.Now().UTC().Add(sessionTTL)
	err = m.store.CreateSession(ctx, store.Session{
		TokenHash: HashToken(rawToken),
		CSRFToken: csrfToken,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/admin",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.secureCookie,
	})
	return nil
}

func (m *Manager) Logout(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = m.store.DeleteSession(ctx, HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/admin",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.secureCookie,
	})
}

func (m *Manager) CurrentSession(r *http.Request) (store.Session, bool) {
	if sess, ok := r.Context().Value(sessionCtxKey).(store.Session); ok {
		return sess, true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return store.Session{}, false
	}
	sess, err := m.store.GetSession(r.Context(), HashToken(c.Value))
	if err != nil {
		return store.Session{}, false
	}
	return sess, true
}

func CSRFToken(r *http.Request) string {
	if sess, ok := r.Context().Value(sessionCtxKey).(store.Session); ok {
		return sess.CSRFToken
	}
	return ""
}

func (m *Manager) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := m.CurrentSession(r)
		if !ok {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/admin/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		ctx := context.WithValue(r.Context(), sessionCtxKey, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *Manager) RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		sess, ok := m.CurrentSession(r)
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxAdminBodyBytes)

		token := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
		if token == "" {
			var parseErr error
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				parseErr = r.ParseMultipartForm(6 << 20)
			} else {
				parseErr = r.ParseForm()
			}
			var maxErr *http.MaxBytesError
			if errors.As(parseErr, &maxErr) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			token = strings.TrimSpace(r.FormValue("csrf_token"))
		}

		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(sess.CSRFToken)) != 1 {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
