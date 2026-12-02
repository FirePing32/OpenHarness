package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeDB struct {
	err  error
	migs int
}

func (f fakeDB) Ping(context.Context) error { return f.err }
func (f fakeDB) AppliedMigrations(context.Context) (int, error) {
	return f.migs, nil
}

func newServer(db *fakeDB) *Server {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil)), started: time.Now(), version: "test", commit: "abc"}
	if db != nil {
		s.db, s.migs = db, db
	}
	return s
}

func get(t *testing.T, h http.Handler, path string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func TestHealthzNeverTouchesDB(t *testing.T) {
	h := newServer(&fakeDB{err: errors.New("down")}).Handler()
	rec, body := get(t, h, "/healthz", nil)
	if rec.Code != 200 || body["status"] != "ok" {
		t.Fatalf("healthz = %d %v", rec.Code, body)
	}
}

func TestReadyz(t *testing.T) {
	for name, tc := range map[string]struct {
		db   *fakeDB
		code int
		want string
	}{
		"ok":             {&fakeDB{}, 200, "ok"},
		"db down":        {&fakeDB{err: errors.New("dial tcp: refused")}, 503, "down"},
		"not configured": {nil, 503, "not_configured"},
	} {
		t.Run(name, func(t *testing.T) {
			rec, body := get(t, newServer(tc.db).Handler(), "/readyz", nil)
			if rec.Code != tc.code || body["db"] != tc.want {
				t.Fatalf("readyz = %d %v", rec.Code, body)
			}
		})
	}
}

func TestStatusHidesDriverErrors(t *testing.T) {
	rec, _ := get(t, newServer(&fakeDB{err: errors.New("password authentication failed for user neon")}).Handler(), "/v1/status", nil)
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "neon") {
		t.Fatalf("status leaked driver error: %s", rec.Body.String())
	}
	_, body := get(t, newServer(&fakeDB{migs: 3}).Handler(), "/v1/status", nil)
	db := body["db"].(map[string]any)
	if db["status"] != "ok" || db["migrations"] != float64(3) || body["version"] != "test" {
		t.Fatalf("status = %v", body)
	}
}

func TestRequestIDAndHeaders(t *testing.T) {
	h := newServer(nil).Handler()
	rec, _ := get(t, h, "/healthz", map[string]string{"X-Request-Id": "web-1234abcd"})
	if rec.Header().Get("X-Request-Id") != "web-1234abcd" {
		t.Fatalf("well-formed request id not propagated: %q", rec.Header().Get("X-Request-Id"))
	}
	rec, _ = get(t, h, "/healthz", map[string]string{"X-Request-Id": "<script>"})
	if id := rec.Header().Get("X-Request-Id"); id == "<script>" || len(id) != 24 {
		t.Fatalf("bad request id should be replaced, got %q", id)
	}
	for _, k := range []string{"X-Content-Type-Options", "X-Frame-Options", "Content-Security-Policy", "Cache-Control"} {
		if rec.Header().Get(k) == "" {
			t.Errorf("missing %s", k)
		}
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	h := newServer(nil).Handler()
	if rec, body := get(t, h, "/v1/nope", nil); rec.Code != 404 || body["error"] == nil {
		t.Fatalf("unknown route = %d %v", rec.Code, body)
	}
	req := httptest.NewRequest("POST", "/v1/status", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /v1/status = %d, want 405", rec.Code)
	}
}

// TestRealDatabase runs against Postgres when TEST_DATABASE_URL is set (CI
// provides one with migrations applied); it is skipped otherwise.
func TestRealDatabase(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	p, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	s := &Server{db: pool{p}, migs: pool{p}, log: slog.New(slog.NewTextHandler(io.Discard, nil)), started: time.Now()}
	rec, body := get(t, s.Handler(), "/v1/status", nil)
	db := body["db"].(map[string]any)
	if rec.Code != 200 || db["status"] != "ok" {
		t.Fatalf("status against real DB = %d %v", rec.Code, body)
	}
	if n, ok := db["migrations"].(float64); !ok || n < 1 {
		t.Fatalf("expected at least one applied migration, got %v", db["migrations"])
	}
}
