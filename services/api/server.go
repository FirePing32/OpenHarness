package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"time"
)

// Pinger is the slice of *pgxpool.Pool the server needs; tests swap in a fake.
type Pinger interface {
	Ping(ctx context.Context) error
}

// MigrationCounter reports how many migrations have been applied.
type MigrationCounter interface {
	AppliedMigrations(ctx context.Context) (int, error)
}

// Server is the OpenHarness control-plane API. Phase 0 serves only health
// and status; authenticated resources arrive in Phase 1.
type Server struct {
	db      Pinger           // nil when DATABASE_URL is not set
	migs    MigrationCounter // nil when DATABASE_URL is not set
	log     *slog.Logger
	started time.Time
	version string
	commit  string
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /v1/status", s.status)
	// GET-only so a wrong method on a real route still answers 405, not 404.
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not_found", "message": "no such route"}})
	})
	return s.recoverer(s.requestID(s.logRequests(securityHeaders(limitBody(mux)))))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// healthz is liveness: the process is up. It never touches the database, so a
// database outage does not get the container restarted in a loop.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// readyz is readiness: the service can do useful work, i.e. reach Postgres.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	db := s.checkDB(r.Context())
	code := http.StatusOK
	if db["status"] != "ok" {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{"status": map[bool]string{true: "ready", false: "not_ready"}[code == http.StatusOK], "db": db["status"]})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":       "openharness-api",
		"version":       s.version,
		"commit":        s.commit,
		"uptimeSeconds": int(time.Since(s.started).Seconds()),
		"db":            s.checkDB(r.Context()),
	})
}

// checkDB reports database health without leaking driver errors to clients;
// the detail goes to the log instead.
func (s *Server) checkDB(ctx context.Context) map[string]any {
	if s.db == nil {
		return map[string]any{"status": "not_configured"}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	start := time.Now()
	if err := s.db.Ping(ctx); err != nil {
		s.log.Warn("database ping failed", "err", err.Error())
		return map[string]any{"status": "down"}
	}
	out := map[string]any{"status": "ok", "latencyMs": time.Since(start).Milliseconds()}
	if s.migs != nil {
		if n, err := s.migs.AppliedMigrations(ctx); err == nil {
			out["migrations"] = n
		} else {
			s.log.Warn("migration count failed", "err", err.Error())
		}
	}
	return out
}

// ---------------------------------------------------------------- middleware

type ctxKey struct{}

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// requestID accepts a well-formed X-Request-Id from the web app (so one id
// follows a request across services) and mints one otherwise.
func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if !requestIDRe.MatchString(id) {
			b := make([]byte, 12)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			return // health probes would drown the log
		}
		id, _ := r.Context().Value(ctxKey{}).(string)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.code,
			"ms", time.Since(start).Milliseconds(), "request_id", id)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("panic", "value", v, "path", r.URL.Path)
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": map[string]any{"code": "internal", "message": "internal error"}})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// limitBody caps request bodies; Phase 0 routes take none, later ones stay small.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next.ServeHTTP(w, r)
	})
}
