package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"example.com/tailgate/internal/api"
	"example.com/tailgate/internal/config"
	"example.com/tailgate/internal/proxy"
	"example.com/tailgate/internal/store"
)

const version = "0.1.0"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			fmt.Println("TailGate", version)
			return
		case "healthcheck":
			if err := healthcheck(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	configPath := config.ConfigPath()
	routeStore, err := store.Open(configPath)
	if err != nil {
		logger.Error("open route store", "error", err)
		os.Exit(1)
	}
	if err := ensureLoopback(config.ProxyAddr()); err != nil {
		logger.Error("unsafe proxy listen address", "error", err)
		os.Exit(1)
	}
	if err := ensureLoopback(config.AdminAddr()); err != nil {
		logger.Error("unsafe admin listen address", "error", err)
		os.Exit(1)
	}

	proxyHandler := proxy.NewHandler(routeStore, logger)

	makeProxyServer := func(address string) *http.Server {
		return &http.Server{
			Addr:              address,
			Handler:           proxyHandler,
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       90 * time.Second,
			// No WriteTimeout: proxied responses can be streamed and WebSockets
			// must not be cut off by a short server-side deadline.
		}
	}

	proxyServers := []*http.Server{makeProxyServer(config.ProxyAddr())}
	tailscaleProxyAddr := config.TailscaleProxyAddr()

	if tailscaleProxyAddr != "" {
		if err := ensureTailscaleAddress(tailscaleProxyAddr); err != nil {
			logger.Error("unsafe Tailscale proxy listen address", "error", err)
			os.Exit(1)
		}
		proxyServers = append(proxyServers, makeProxyServer(tailscaleProxyAddr))
	}

	adminServer := &http.Server{
		Addr:              config.AdminAddr(),
		Handler:           api.NewServer(routeStore, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, len(proxyServers)+1)

	for i, server := range proxyServers {
		name := "proxy"
		if i > 0 {
			name = "tailscale-proxy"
		}
		go serve(name, server, logger, errCh)
	}

	go serve("admin", adminServer, logger, errCh)

	logger.Info("TailGate started",
		"version", version,
		"base_domain", routeStore.BaseDomain(),
		"proxy_listen", proxyServers[0].Addr,
		"tailscale_proxy_listen", tailscaleProxyAddr,
		"admin_listen", adminServer.Addr,
		"routes", len(routeStore.List()),
		"config", configPath,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			logger.Error("server stopped unexpectedly", "error", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, server := range proxyServers {
		_ = server.Shutdown(shutdownCtx)
	}
	_ = adminServer.Shutdown(shutdownCtx)
	logger.Info("TailGate stopped")
}

func serve(name string, server *http.Server, logger *slog.Logger, errCh chan<- error) {
	logger.Info("listener starting", "name", name, "address", server.Addr)
	err := server.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		errCh <- fmt.Errorf("%s listener: %w", name, err)
		return
	}
	errCh <- nil
}

func ensureLoopback(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%q must be host:port: %w", address, err)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("%q must bind to localhost/127.0.0.1/::1; TailGate listeners must not be public", address)
	}
	return nil
}

// ensureTailscaleAddress only permits binding to an IP currently
// assigned to the host's tailscale0 interface.
func ensureTailscaleAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%q must be host:port: %w", address, err)
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("%q must contain a literal Tailscale IP", address)
	}

	iface, err := net.InterfaceByName("tailscale0")
	if err != nil {
		return fmt.Errorf("cannot find tailscale0 interface: %w", err)
	}

	addrs, err := iface.Addrs()
	if err != nil {
		return fmt.Errorf("cannot inspect tailscale0 addresses: %w", err)
	}

	for _, addr := range addrs {
		var candidate net.IP

		switch value := addr.(type) {
		case *net.IPNet:
			candidate = value.IP
		case *net.IPAddr:
			candidate = value.IP
		}

		if candidate != nil && candidate.Equal(ip) {
			return nil
		}
	}

	return fmt.Errorf("%q is not assigned to tailscale0; refusing to bind", address)
}

func healthcheck() error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + config.AdminAddr() + "/api/v1/healthz")
	if err != nil {
		return fmt.Errorf("TailGate admin healthcheck failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("TailGate admin healthcheck returned %s", resp.Status)
	}
	return nil
}
