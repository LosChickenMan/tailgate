package proxy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/tailgate/internal/config"
	"example.com/tailgate/internal/store"
)

func TestProxyRoutesByHostAndPreservesPath(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, r.Host+" "+r.URL.Path+" "+r.URL.Query().Get("q"))
	}))
	defer upstream.Close()

	s, err := store.Open(filepath.Join(t.TempDir(), "routes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Upsert(config.Route{Domain: "portfolio.choudhuryhomeserver.dedyn.io", Upstream: upstream.URL, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "http://portfolio.choudhuryhomeserver.dedyn.io/hello/world?q=tailgate", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got, want := strings.TrimSpace(w.Body.String()), "portfolio.choudhuryhomeserver.dedyn.io /hello/world tailgate"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := w.Header().Get("X-TailGate-Route"); got != "portfolio.choudhuryhomeserver.dedyn.io" {
		t.Fatalf("route marker missing: %q", got)
	}
}

func TestProxyRejectsUnknownHost(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "routes.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "http://not-registered.choudhuryhomeserver.dedyn.io/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown host, got %d", w.Code)
	}
}
