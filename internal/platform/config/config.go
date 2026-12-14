// Package config loads the application configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the runtime configuration.
type Config struct {
	// Env is "production" (default) or "development".
	Env               string
	Listen            string
	BaseURL           *url.URL
	DatabaseURL       string
	DataDir           string
	LogLevel          string
	DemoMode          bool
	MaxUploadBytes    int64
	AttachmentQuota   int64
	TrustProxy        bool
	SchedulerInterval time.Duration
	// PushHosts overrides the allowed Web Push service host suffixes (comma separated).
	PushHosts []string
}

// Secure reports whether cookies must be marked Secure (HTTPS base URL).
func (c Config) Secure() bool { return c.BaseURL.Scheme == "https" }

// Production reports whether the instance runs in production mode.
func (c Config) Production() bool { return c.Env != "development" }

// Origin returns scheme://host[:port] of the base URL.
func (c Config) Origin() string { return c.BaseURL.Scheme + "://" + c.BaseURL.Host }

// RPID returns the WebAuthn relying party ID (host without port).
func (c Config) RPID() string { return c.BaseURL.Hostname() }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

// Load reads and validates the configuration. Secrets may be supplied via
// <NAME>_FILE variables pointing to files (Docker secrets).
func Load() (Config, error) {
	c := Config{
		Env:      env("SACKGELD_ENV", "production"),
		Listen:   env("SACKGELD_LISTEN", ":8080"),
		DataDir:  env("SACKGELD_DATA_DIR", "./data"),
		LogLevel: env("SACKGELD_LOG_LEVEL", "info"),
	}
	dbURL := env("SACKGELD_DATABASE_URL", "")
	if f := env("SACKGELD_DATABASE_URL_FILE", ""); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("read SACKGELD_DATABASE_URL_FILE: %w", err)
		}
		dbURL = strings.TrimSpace(string(b))
	}
	if dbURL == "" {
		return c, errors.New("SACKGELD_DATABASE_URL is required")
	}
	c.DatabaseURL = dbURL
	base, err := url.Parse(env("SACKGELD_BASE_URL", "http://localhost:8080"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return c, errors.New("SACKGELD_BASE_URL must be an absolute http(s) URL")
	}
	base.Path, base.RawQuery, base.Fragment = "", "", ""
	c.BaseURL = base
	if c.Env != "production" && c.Env != "development" {
		return c, errors.New("SACKGELD_ENV must be production or development")
	}
	if net.ParseIP(base.Hostname()) != nil {
		return c, errors.New("SACKGELD_BASE_URL must use a domain name, not an IP address (passkeys are bound to a domain; use localhost for local tests)")
	}
	if c.Production() && base.Scheme != "https" && base.Hostname() != "localhost" {
		return c, errors.New("production requires an https SACKGELD_BASE_URL (passkeys need a secure context)")
	}
	c.DemoMode, _ = strconv.ParseBool(env("SACKGELD_DEMO_MODE", "false"))
	if c.DemoMode && c.Production() {
		return c, errors.New("SACKGELD_DEMO_MODE must not be enabled in production (set SACKGELD_ENV=development)")
	}
	c.TrustProxy, _ = strconv.ParseBool(env("SACKGELD_TRUST_PROXY", "false"))
	c.MaxUploadBytes, err = strconv.ParseInt(env("SACKGELD_MAX_UPLOAD_BYTES", "5242880"), 10, 64)
	if err != nil || c.MaxUploadBytes < 1024 || c.MaxUploadBytes > 50<<20 {
		return c, errors.New("SACKGELD_MAX_UPLOAD_BYTES must be between 1 KiB and 50 MiB")
	}
	c.AttachmentQuota, err = strconv.ParseInt(env("SACKGELD_ATTACHMENT_QUOTA_BYTES", "524288000"), 10, 64)
	if err != nil || c.AttachmentQuota < 0 {
		return c, errors.New("SACKGELD_ATTACHMENT_QUOTA_BYTES must be a non-negative integer")
	}
	c.SchedulerInterval, err = time.ParseDuration(env("SACKGELD_SCHEDULER_INTERVAL", "30s"))
	if err != nil || c.SchedulerInterval < time.Second {
		return c, errors.New("SACKGELD_SCHEDULER_INTERVAL must be a duration >= 1s")
	}
	if h := env("SACKGELD_PUSH_HOSTS", ""); h != "" {
		for _, x := range strings.Split(h, ",") {
			if x = strings.TrimSpace(x); x != "" {
				c.PushHosts = append(c.PushHosts, x)
			}
		}
	}
	return c, nil
}
