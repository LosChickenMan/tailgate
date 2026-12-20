package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"example.com/tailgate/internal/config"
	"example.com/tailgate/internal/store"
	"example.com/tailgate/web"
)

type Server struct {
	store *store.Store
	log   *slog.Logger
}

func NewServer(routeStore *store.Store, logger *slog.Logger) *Server {
	return &Server{store: routeStore, log: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/healthz", s.health)
	mux.HandleFunc("GET /api/v1/caddy/ask", s.askCaddy)
	mux.HandleFunc("GET /api/v1/routes", s.listRoutes)
	mux.HandleFunc("POST /api/v1/routes", s.createRoute)
	mux.HandleFunc("PUT /api/v1/routes/{domain}", s.updateRoute)
	mux.HandleFunc("DELETE /api/v1/routes/{domain}", s.deleteRoute)
	mux.HandleFunc("GET /api/v1/routes/{domain}/health", s.checkRoute)
	mux.HandleFunc("GET /", s.dashboard)
	return s.securityHeaders(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "tailgate"})
}

// askCaddy is intentionally fast and read-only. Caddy calls it during an
// on-demand TLS handshake; only enabled routes in the configured suffix pass.
func (s *Server) askCaddy(w http.ResponseWriter, r *http.Request) {
	domain, err := config.NormalizeDomain(r.URL.Query().Get("domain"))
	if err != nil || !s.store.AllowsDomain(domain) {
		http.Error(w, "domain not registered", http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) listRoutes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"base_domain": s.store.BaseDomain(),
		"routes":      s.store.List(),
	})
}

func (s *Server) createRoute(w http.ResponseWriter, r *http.Request) {
	var route config.Route
	if err := decodeJSON(w, r, &route); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.Upsert(route); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.log.Info("route saved", "domain", route.Domain, "enabled", route.Enabled, "upstream", route.Upstream)
	writeJSON(w, http.StatusCreated, route)
}

func (s *Server) updateRoute(w http.ResponseWriter, r *http.Request) {
	domain, err := routeDomain(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var route config.Route
	if err := decodeJSON(w, r, &route); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if route.Domain != "" && !strings.EqualFold(strings.TrimSuffix(route.Domain, "."), domain) {
		writeError(w, http.StatusBadRequest, "body domain must match URL domain")
		return
	}
	route.Domain = domain
	if err := s.store.Upsert(route); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.log.Info("route updated", "domain", domain, "enabled", route.Enabled, "upstream", route.Upstream)
	writeJSON(w, http.StatusOK, route)
}

func (s *Server) deleteRoute(w http.ResponseWriter, r *http.Request) {
	domain, err := routeDomain(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.Delete(domain); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "route not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Info("route deleted", "domain", domain)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) checkRoute(w http.ResponseWriter, r *http.Request) {
	domain, err := routeDomain(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	route, ok := s.store.Get(domain)
	if !ok {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}
	if !route.Enabled {
		writeJSON(w, http.StatusOK, map[string]any{"domain": domain, "healthy": false, "detail": "route is disabled"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, route.Upstream, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"domain": domain, "healthy": false, "detail": err.Error(), "duration_ms": time.Since(started).Milliseconds()})
		return
	}
	_ = resp.Body.Close()
	writeJSON(w, http.StatusOK, map[string]any{
		"domain":      domain,
		"healthy":     true,
		"status_code": resp.StatusCode,
		"duration_ms": time.Since(started).Milliseconds(),
	})
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, web.IndexHTML)
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:")
		next.ServeHTTP(w, r)
	})
}

func routeDomain(r *http.Request) (string, error) {
	domain, err := url.PathUnescape(r.PathValue("domain"))
	if err != nil {
		return "", fmt.Errorf("invalid domain path")
	}
	return config.NormalizeDomain(domain)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
