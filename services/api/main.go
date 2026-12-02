// Command api is the OpenHarness control-plane API (see the production plan).
// It is internal: only the Next.js web app calls it, over the private network.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Set at build time with -ldflags "-X main.version=… -X main.commit=…".
var (
	version = "dev"
	commit  = "unknown"
)

// pool adapts *pgxpool.Pool to the server's interfaces.
type pool struct{ *pgxpool.Pool }

// AppliedMigrations counts rows in Drizzle's migration journal.
func (p pool) AppliedMigrations(ctx context.Context) (int, error) {
	var n int
	err := p.QueryRow(ctx, `SELECT count(*) FROM drizzle.__drizzle_migrations`).Scan(&n)
	return n, err
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz on the local port and exit (container health checks)")
	flag.Parse()
	addr := net.JoinHostPort(env("HOST", "0.0.0.0"), env("PORT", "8080"))

	if *healthcheck {
		c := &http.Client{Timeout: 3 * time.Second}
		resp, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", env("PORT", "8080")) + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "unhealthy:", err)
			os.Exit(1)
		}
		return
	}

	level := slog.LevelInfo
	if env("LOG_LEVEL", "info") == "debug" {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s := &Server{log: log, started: time.Now(), version: version, commit: commit}
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			log.Error("invalid DATABASE_URL", "err", err.Error())
			os.Exit(1)
		}
		cfg.MaxConns = 5 // Neon's free tier allows few connections; the pooled URL multiplexes them
		cfg.MaxConnIdleTime = 5 * time.Minute
		p, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			log.Error("database pool", "err", err.Error())
			os.Exit(1)
		}
		defer p.Close()
		s.db, s.migs = pool{p}, pool{p}
	} else {
		log.Warn("DATABASE_URL not set; /readyz will report not_ready")
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("api listening", "addr", addr, "version", version, "commit", commit)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server", "err", err.Error())
		os.Exit(1)
	}
}
