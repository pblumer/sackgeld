// Package httpx contains HTTP infrastructure: security headers, CSRF tokens,
// client IP resolution, request ids and a database-backed rate limiter.
package httpx

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// CSP is the Content Security Policy. No inline scripts or styles are used.
const CSP = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"

// SecurityHeaders sets defensive HTTP headers on every response.
func SecurityHeaders(secure bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", CSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(self), geolocation=(), microphone=(), payment=(), usb=(), interest-cohort=()")
		if secure {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// CSRFToken derives the per-session CSRF token from the session's secret.
func CSRFToken(secret []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("sackgeld-csrf-v1"))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// ValidCSRF compares a submitted token with the expected token in constant time.
func ValidCSRF(secret []byte, token string) bool {
	if token == "" || len(secret) == 0 {
		return false
	}
	return hmac.Equal([]byte(CSRFToken(secret)), []byte(token))
}

// SameOrigin reports whether an unsafe request comes from the application's own
// origin, based on the Origin header or Fetch Metadata.
func SameOrigin(r *http.Request, origin string) bool {
	if o := r.Header.Get("Origin"); o != "" {
		return o == origin
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return true
	}
	return false
}

// ClientIP returns the client address. With trustProxy, the rightmost
// X-Forwarded-For entry (added by the trusted reverse proxy) is used.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// RequestID returns a new random correlation id.
func RequestID() string { return ids.Token(9) }

// RateLimiter is a fixed-window limiter stored in PostgreSQL so that it works
// across restarts and multiple instances.
type RateLimiter struct {
	DB db.Querier
}

// Allow increments the counter for key in the current window and reports whether
// the limit is still respected. On database errors it fails closed.
func (l *RateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) bool {
	start := time.Now().Truncate(window)
	var n int
	err := l.DB.QueryRow(ctx, `INSERT INTO rate_limits (key, window_start, count) VALUES ($1, $2, 1)
		ON CONFLICT (key, window_start) DO UPDATE SET count = rate_limits.count + 1 RETURNING count`, key, start).Scan(&n)
	if err != nil {
		return false
	}
	return n <= limit
}

// Cleanup removes expired windows.
func (l *RateLimiter) Cleanup(ctx context.Context) error {
	_, err := l.DB.Exec(ctx, `DELETE FROM rate_limits WHERE window_start < now() - interval '1 day'`)
	return err
}
