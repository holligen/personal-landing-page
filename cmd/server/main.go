package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/holligen/personal-landing-page/internal/auth"
	"github.com/holligen/personal-landing-page/internal/db"
	"github.com/holligen/personal-landing-page/internal/handler"
	"github.com/holligen/personal-landing-page/internal/store"
)

func main() {
	hashPass := flag.String("hash-password", "", "generate an Argon2id hash for ADMIN_PASSWORD_HASH and exit")
	flag.Parse()

	if *hashPass != "" {
		h, err := auth.HashPassword(*hashPass)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error hashing password: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(h)
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	port := envOr("PORT", "8080")
	dataDir := envOr("DATA_DIR", "./data")
	appEnv := envOr("ENV", "development")
	trustProxy := os.Getenv("TRUST_PROXY") == "true"
	adminUser := envOr("ADMIN_USER", "admin")
	adminPassHash := trimQuotes(os.Getenv("ADMIN_PASSWORD_HASH"))

	if adminPassHash == "" {
		if appEnv == "production" {
			slog.Warn("ADMIN_PASSWORD_HASH is not set in production; /admin login is disabled until configured")
		} else {
			devHash, err := auth.HashPassword("admin")
			if err != nil {
				slog.Error("generate dev password hash", "err", err)
				os.Exit(1)
			}
			adminPassHash = devHash
			slog.Warn("DEV MODE: using default admin credentials (username=admin, password=admin); set ADMIN_PASSWORD_HASH for production")
		}
	}

	ctx, cancelMaintenance := context.WithCancel(context.Background())
	defer cancelMaintenance()

	sqlDB, err := db.Open(ctx, dataDir)
	if err != nil {
		slog.Error("initialize database", "err", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	st := store.New(sqlDB)
	authMgr := auth.NewManager(st, adminUser, adminPassHash, appEnv == "production")
	h := handler.New(st, authMgr)
	h.SetTrustProxy(trustProxy)
	h.Prune(ctx)

	// Periodic maintenance: prune expired sessions and idle rate-limiter keys.
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.Prune(ctx)
			}
		}
	}()

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           h.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server starting", "addr", "http://localhost:"+port, "env", appEnv, "data_dir", dataDir, "trust_proxy", trustProxy)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		slog.Error("server error", "err", err)
		os.Exit(1)
	case sig := <-stop:
		slog.Info("shutting down", "signal", sig.String())
		cancelMaintenance()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("graceful shutdown failed", "err", err)
		}
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func trimQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
