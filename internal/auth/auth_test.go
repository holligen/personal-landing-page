package auth_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/holligen/personal-landing-page/internal/auth"
	"github.com/holligen/personal-landing-page/internal/db"
	"github.com/holligen/personal-landing-page/internal/store"
)

func TestRateLimiterWindowAndPrune(t *testing.T) {
	rl := auth.NewRateLimiter(2, 40*time.Millisecond)

	for i := 1; i <= 2; i++ {
		if !rl.Allow("1.2.3.4") {
			t.Fatalf("request %d of 2 should be allowed", i)
		}
	}
	if rl.Allow("1.2.3.4") {
		t.Fatalf("3rd request inside window should be blocked")
	}

	time.Sleep(55 * time.Millisecond)
	rl.Prune()

	if !rl.Allow("1.2.3.4") {
		t.Fatalf("request after window + Prune should be allowed")
	}
}

func TestExpiredSessionIsRejected(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer sqlDB.Close()

	st := store.New(sqlDB)
	tokenHash := auth.HashToken("expired-raw-token")
	err = st.CreateSession(ctx, store.Session{
		TokenHash: tokenHash,
		CSRFToken: "csrf123",
		ExpiresAt: time.Now().UTC().Add(-1 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if _, err := st.GetSession(ctx, tokenHash); err == nil {
		t.Fatalf("expected expired session lookup to fail")
	}
}

func TestArgon2idHashAndVerify(t *testing.T) {
	// Use a passphrase > 72 bytes to verify no bcrypt-style 72-byte truncation occurs.
	prefix := strings.Repeat("correct-horse-battery-staple-", 3) // 87 bytes
	passA := prefix + "alpha"
	passB := prefix + "bravo"

	encoded, err := auth.HashPassword(passA)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$") {
		t.Fatalf("expected PHC argon2id prefix, got %q", encoded)
	}
	if !auth.VerifyPassword(encoded, passA) {
		t.Fatalf("VerifyPassword() rejected matching password")
	}
	if auth.VerifyPassword(encoded, passB) {
		t.Fatalf("VerifyPassword() accepted password differing after byte 72")
	}
	if auth.VerifyPassword("$2a$10$legacybcrypthashshouldberejected", passA) {
		t.Fatalf("VerifyPassword() accepted non-argon2id hash")
	}
}
