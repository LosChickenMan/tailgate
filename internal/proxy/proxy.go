package proxy

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"example.com/tailgate/internal/store"
)

type Handler struct {
	store *store.Store
	log   *slog.Logger
}

func NewHandler(routeStore *store.Store, logger *slog.Logger) *Handler {
	return &Handler{store: routeStore, log: logger}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	domain := requestHost(r)
	route, ok := h.store.Get(domain)
	if !ok || !route.Enabled {
		http.Error(w, "TailGate: no active route for this hostname", http.StatusNotFound)
		return
	}

	target, err := url.Parse(route.Upstream)
	if err != nil {
		http.Error(w, "TailGate: invalid upstream configuration", http.StatusBadGateway)
		h.log.Error("parse upstream", "domain", domain, "error", err)
		return
	}

	started := time.Now()
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			originalHost := pr.In.Host
			originalForwardedFor := pr.In.Header.Get("X-Forwarded-For")
			pr.SetURL(target)
			// Preserve the requested hostname for applications that use it to
			// generate absolute URLs, redirects, cookies, or virtual-host routes.
			pr.Out.Host = originalHost
			if originalForwardedFor != "" {
				pr.Out.Header.Set("X-Forwarded-For", originalForwardedFor)
			}
			if proto := pr.In.Header.Get("X-Forwarded-Proto"); proto != "" {
				pr.Out.Header.Set("X-Forwarded-Proto", proto)
			}
			pr.Out.Header.Set("X-Forwarded-Host", originalHost)
		},
		FlushInterval: -1,
		ErrorLog:      slog.NewLogLogger(h.log.Handler(), slog.LevelError),
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Set("X-TailGate-Route", route.Domain)
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			h.log.Warn("upstream request failed", "domain", domain, "upstream", route.Upstream, "error", err)
			http.Error(rw, "TailGate: upstream unavailable", http.StatusBadGateway)
		},
	}
	proxy.ServeHTTP(w, r)
	h.log.Info("proxied request", "domain", domain, "upstream", route.Upstream, "method", r.Method, "path", safePath(r.URL.Path), "duration_ms", time.Since(started).Milliseconds())
}

func requestHost(r *http.Request) string {
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(host, ".")
}

func safePath(path string) string {
	if len(path) > 180 {
		return path[:180]
	}
	return path
}
