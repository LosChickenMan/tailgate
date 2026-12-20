package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/tailgate/internal/config"
	"example.com/tailgate/internal/store"
)

func testServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Upsert(config.Route{Domain: "portfolio.choudhuryhomeserver.dedyn.io", Upstream: "http://127.0.0.1:18081", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	return NewServer(s, slog.New(slog.NewTextHandler(io.Discard, nil))), s
}

func TestAskCaddyAllowsOnlyEnabledRegisteredDomain(t *testing.T) {
	server, _ := testServer(t)
	h := server.Handler()

	allowed := httptest.NewRecorder()
	h.ServeHTTP(allowed, httptest.NewRequest(http.MethodGet, "/api/v1/caddy/ask?domain=portfolio.choudhuryhomeserver.dedyn.io", nil))
	if allowed.Code != http.StatusOK {
		t.Fatalf("expected 200 for registered domain, got %d", allowed.Code)
	}

	unknown := httptest.NewRecorder()
	h.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/api/v1/caddy/ask?domain=unknown.choudhuryhomeserver.dedyn.io", nil))
	if unknown.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unknown domain, got %d", unknown.Code)
	}

	outside := httptest.NewRecorder()
	h.ServeHTTP(outside, httptest.NewRequest(http.MethodGet, "/api/v1/caddy/ask?domain=example.com", nil))
	if outside.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outside domain, got %d", outside.Code)
	}
}

func TestAskCaddyRejectsDisabledRoute(t *testing.T) {
	server, s := testServer(t)
	if err := s.Upsert(config.Route{Domain: "portfolio.choudhuryhomeserver.dedyn.io", Upstream: "http://127.0.0.1:18081", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/caddy/ask?domain=portfolio.choudhuryhomeserver.dedyn.io", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disabled route, got %d", w.Code)
	}
}

func TestRoutePersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Route{Domain: "portfolio.choudhuryhomeserver.dedyn.io", Upstream: "http://127.0.0.1:18081", Enabled: true}
	if err := s.Upsert(want); err != nil {
		t.Fatal(err)
	}
	s2, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s2.Get(want.Domain)
	if !ok || got.Upstream != want.Upstream || !got.Enabled {
		t.Fatalf("route not persisted: %#v, found=%v", got, ok)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestRouteCRUDAPI(t *testing.T) {
	server, _ := testServer(t)
	h := server.Handler()
	body := `{"domain":"grafana.choudhuryhomeserver.dedyn.io","upstream":"http://100.83.26.116:3000","description":"Grafana","enabled":true}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/routes", stringsReader(body))
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d body=%s", w.Code, w.Body.String())
	}

	got := httptest.NewRecorder()
	h.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil))
	if got.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", got.Code)
	}

	path := "/api/v1/routes/" + url.PathEscape("grafana.choudhuryhomeserver.dedyn.io")
	deleted := httptest.NewRecorder()
	h.ServeHTTP(deleted, httptest.NewRequest(http.MethodDelete, path, nil))
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d body=%s", deleted.Code, deleted.Body.String())
	}
}

func stringsReader(value string) io.Reader { return strings.NewReader(value) }
