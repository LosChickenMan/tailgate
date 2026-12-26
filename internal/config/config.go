package config

import (
	"errors"
	"os"
	"strings"
)

const (
	DefaultProxyAddr  = "127.0.0.1:18084"
	DefaultAdminAddr  = "127.0.0.1:18085"
	DefaultBaseDomain = "choudhuryhomeserver.dedyn.io"
)

type Config struct {
	BaseDomain string  `json:"base_domain"`
	Routes     []Route `json:"routes"`
}

type Route struct {
	Domain      string `json:"domain"`
	Upstream    string `json:"upstream"`
	Description string `json:"description,omitempty"`
	Enabled     bool   `json:"enabled"`
}

func ProxyAddr() string {
	return envOr("TAILGATE_PROXY_ADDR", DefaultProxyAddr)
}

func TailscaleProxyAddr() string {
	return strings.TrimSpace(os.Getenv("TAILGATE_TAILSCALE_PROXY_ADDR"))
}

func AdminAddr() string {
	return envOr("TAILGATE_ADMIN_ADDR", DefaultAdminAddr)
}

func ConfigPath() string {
	return envOr("TAILGATE_CONFIG", "./data/config.json")
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func Default() Config {
	return Config{
		BaseDomain: DefaultBaseDomain,
		Routes:     []Route{},
	}
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.BaseDomain) == "" {
		return errors.New("base_domain is required")
	}
	if _, err := NormalizeDomain(c.BaseDomain); err != nil {
		return errors.New("base_domain: " + err.Error())
	}
	seen := make(map[string]struct{}, len(c.Routes))
	for i, route := range c.Routes {
		normalized, err := NormalizeDomain(route.Domain)
		if err != nil {
			return errors.New("routes[" + itoa(i) + "].domain: " + err.Error())
		}
		if !IsUnderBaseDomain(normalized, c.BaseDomain) {
			return errors.New("routes[" + itoa(i) + "].domain must be the base domain or a subdomain of " + c.BaseDomain)
		}
		if _, ok := seen[normalized]; ok {
			return errors.New("duplicate route domain: " + normalized)
		}
		seen[normalized] = struct{}{}
		if err := ValidateUpstream(route.Upstream); err != nil {
			return errors.New("routes[" + itoa(i) + "].upstream: " + err.Error())
		}
	}
	return nil
}

func NormalizeDomain(value string) (string, error) {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimSuffix(value, ".")
	if value == "" || len(value) > 253 {
		return "", errors.New("domain is empty or too long")
	}
	for _, label := range strings.Split(value, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", errors.New("invalid DNS label")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("DNS labels cannot start or end with a hyphen")
		}
		for _, r := range label {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') {
				return "", errors.New("only ASCII letters, digits and hyphens are supported")
			}
		}
	}
	return value, nil
}

func IsUnderBaseDomain(domain, base string) bool {
	base = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(base)), ".")
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	return domain == base || strings.HasSuffix(domain, "."+base)
}

// ValidateUpstream intentionally accepts only HTTP(S) origin URLs. Paths and
// query strings belong in the application route configuration, not upstreams.
func ValidateUpstream(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("upstream is required")
	}
	u, err := parseURL(value)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("scheme must be http or https")
	}
	if u.Host == "" || u.User != nil {
		return errors.New("upstream must include a host and cannot contain credentials")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("upstream must be an origin only, e.g. http://127.0.0.1:3000")
	}
	return nil
}
