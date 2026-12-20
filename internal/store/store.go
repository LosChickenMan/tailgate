package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"example.com/tailgate/internal/config"
)

type Store struct {
	mu   sync.RWMutex
	path string
	cfg  config.Config
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("config path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create config directory: %w", err)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := config.Default()
		s := &Store{path: path, cfg: cfg}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg config.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Routes == nil {
		cfg.Routes = []config.Route{}
	}
	baseDomain, err := config.NormalizeDomain(cfg.BaseDomain)
	if err != nil {
		return nil, fmt.Errorf("invalid config: base_domain: %w", err)
	}
	cfg.BaseDomain = baseDomain
	for i := range cfg.Routes {
		domain, err := config.NormalizeDomain(cfg.Routes[i].Domain)
		if err != nil {
			return nil, fmt.Errorf("invalid config: routes[%d].domain: %w", i, err)
		}
		cfg.Routes[i].Domain = domain
		cfg.Routes[i].Upstream = strings.TrimSpace(cfg.Routes[i].Upstream)
		cfg.Routes[i].Description = strings.TrimSpace(cfg.Routes[i].Description)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return &Store{path: path, cfg: cfg}, nil
}

func (s *Store) BaseDomain() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.BaseDomain
}

func (s *Store) List() []config.Route {
	s.mu.RLock()
	defer s.mu.RUnlock()
	routes := append([]config.Route{}, s.cfg.Routes...)
	sort.Slice(routes, func(i, j int) bool { return routes[i].Domain < routes[j].Domain })
	return routes
}

func (s *Store) Get(domain string) (config.Route, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, route := range s.cfg.Routes {
		if route.Domain == domain {
			return route, true
		}
	}
	return config.Route{}, false
}

func (s *Store) AllowsDomain(domain string) bool {
	normalized, err := config.NormalizeDomain(domain)
	if err != nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !config.IsUnderBaseDomain(normalized, s.cfg.BaseDomain) {
		return false
	}
	for _, route := range s.cfg.Routes {
		if route.Domain == normalized && route.Enabled {
			return true
		}
	}
	return false
}

func (s *Store) Upsert(route config.Route) error {
	domain, err := config.NormalizeDomain(route.Domain)
	if err != nil {
		return err
	}
	route.Domain = domain
	route.Upstream = trim(route.Upstream)
	route.Description = trim(route.Description)
	if !config.IsUnderBaseDomain(route.Domain, s.BaseDomain()) {
		return fmt.Errorf("domain must be the base domain or a subdomain of %s", s.BaseDomain())
	}
	if err := config.ValidateUpstream(route.Upstream); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	original := config.Config{BaseDomain: s.cfg.BaseDomain, Routes: append([]config.Route(nil), s.cfg.Routes...)}
	updated := false
	for i := range s.cfg.Routes {
		if s.cfg.Routes[i].Domain == route.Domain {
			s.cfg.Routes[i] = route
			updated = true
			break
		}
	}
	if !updated {
		s.cfg.Routes = append(s.cfg.Routes, route)
	}
	if err := s.saveLocked(); err != nil {
		s.cfg = original
		return err
	}
	return nil
}

func (s *Store) Delete(domain string) error {
	domain, err := config.NormalizeDomain(domain)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	original := config.Config{BaseDomain: s.cfg.BaseDomain, Routes: append([]config.Route(nil), s.cfg.Routes...)}
	for i := range s.cfg.Routes {
		if s.cfg.Routes[i].Domain == domain {
			s.cfg.Routes = append(s.cfg.Routes[:i], s.cfg.Routes[i+1:]...)
			if err := s.saveLocked(); err != nil {
				s.cfg = original
				return err
			}
			return nil
		}
	}
	return os.ErrNotExist
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("create config temp file: %w", err)
	}
	if err := f.Chmod(0600); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("secure config temp file: %w", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("write config: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("sync config: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close config: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func trim(value string) string { return strings.TrimSpace(value) }
