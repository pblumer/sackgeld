// Package web implements the server-rendered user interface (HTML + HTMX) and the
// versioned JSON API. Handlers only translate HTTP to application service calls;
// all business rules live in the domain packages.
package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/analytics"
	"github.com/pblumer/sackgeld/internal/attachments"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/exports"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/i18n"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/config"
	"github.com/pblumer/sackgeld/internal/platform/httpx"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	webassets "github.com/pblumer/sackgeld/web"
)

// Version is set at build time.
var Version = "0.1.0-beta.1"

// Services bundles the application services used by the web layer.
type Services struct {
	Pool          *pgxpool.Pool
	Clock         clock.Clock
	Ledger        *ledger.Service
	Identity      *identity.Service
	Family        *family.Service
	Categories    *categories.Service
	Cash          *cash.Service
	Spending      *spending.Service
	Savings       *savings.Service
	Allowance     *allowance.Service
	Requests      *requests.Service
	Analytics     *analytics.Service
	Notifications *notifications.Service
	Attachments   *attachments.Service
	Exports       *exports.Service
}

// Server is the HTTP server.
type Server struct {
	Services
	Cfg     config.Config
	Log     *slog.Logger
	I18n    *i18n.Bundle
	Limiter *httpx.RateLimiter
	pages   map[string]*template.Template
	static  fs.FS
	// assetHash is a content hash of all static assets for cache busting.
	assetHash string
	// Ready reports whether background processing is healthy (readiness).
	Ready func(ctx context.Context) error
}

type ctxKey int

const (
	keySession ctxKey = iota
)

// New constructs the server and parses templates.
func New(cfg config.Config, log *slog.Logger, svc Services) (*Server, error) {
	bundle, err := i18n.Load(mustSub(webassets.Locales, "locales"))
	if err != nil {
		return nil, err
	}
	s := &Server{Services: svc, Cfg: cfg, Log: log, I18n: bundle, Limiter: &httpx.RateLimiter{DB: svc.Pool}}
	s.static = mustSub(webassets.Static, "static")
	s.assetHash = hashFS(s.static)
	if err := s.parseTemplates(); err != nil {
		return nil, err
	}
	return s, nil
}

func mustSub(f fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

func hashFS(f fs.FS) string {
	h := sha256.New()
	_ = fs.WalkDir(f, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := fs.ReadFile(f, p)
		h.Write([]byte(p))
		h.Write(b)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// Handler returns the fully wrapped HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	s.apiRoutes(mux)
	var h http.Handler = mux
	h = s.withSession(h)
	h = s.withRecover(h)
	h = s.withRequestLog(h)
	h = httpx.SecurityHeaders(s.Cfg.Secure(), h)
	return h
}

// ---------------------------------------------------------------------------
// Cookies
// ---------------------------------------------------------------------------

func (s *Server) cookieName(base string) string {
	if s.Cfg.Secure() {
		return "__Host-" + base
	}
	return base
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration, sameSite http.SameSite) {
	c := &http.Cookie{Name: s.cookieName(name), Value: value, Path: "/", HttpOnly: true, Secure: s.Cfg.Secure(), SameSite: sameSite}
	if maxAge > 0 {
		c.MaxAge = int(maxAge.Seconds())
	} else if maxAge < 0 {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (s *Server) cookie(r *http.Request, name string) string {
	c, err := r.Cookie(s.cookieName(name))
	if err != nil {
		return ""
	}
	return c.Value
}

const (
	cookieSession  = "sg_session"
	cookieDevice   = "sg_device"
	cookieCeremony = "sg_ceremony"
	cookieFlash    = "sg_flash"
	cookieLocale   = "sg_locale"
)

func (s *Server) startSession(w http.ResponseWriter, l identity.Login) {
	s.setCookie(w, cookieSession, l.SessionToken, identity.SessionAbsolute, http.SameSiteLaxMode)
	if l.DeviceSecret != "" {
		s.setCookie(w, cookieDevice, l.DeviceSecret, 400*24*time.Hour, http.SameSiteLaxMode)
	}
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rid := httpx.RequestID()
		w.Header().Set("X-Request-Id", rid)
		ctx := audit.WithCorrelation(r.Context(), rid)
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r.WithContext(ctx))
		if strings.HasPrefix(r.URL.Path, "/static/") && sw.status < 400 {
			return
		}
		// Only the route path is logged, never query strings (they may contain invitation tokens).
		s.Log.Info("http", "method", r.Method, "path", logPath(r.URL.Path), "status", sw.status,
			"duration_ms", time.Since(start).Milliseconds(), "request_id", rid)
	})
}

// logPath removes identifiers from paths to avoid logging personal references.
func logPath(p string) string {
	parts := strings.Split(p, "/")
	for i, x := range parts {
		if len(x) == 36 && strings.Count(x, "-") == 4 {
			parts[i] = ":id"
		}
	}
	return strings.Join(parts, "/")
}

func (s *Server) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.Log.Error("panic", "error", v, "path", logPath(r.URL.Path))
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withSession resolves the session (or a device key) and enforces CSRF protection
// on unsafe methods.
func (s *Server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		sess, err := s.Identity.Authenticate(ctx, s.cookie(r, cookieSession))
		if err != nil {
			// Children's devices without passkeys re-authenticate with their device key.
			if secret := s.cookie(r, cookieDevice); secret != "" {
				if login, lerr := s.Identity.LoginWithDeviceKey(ctx, secret); lerr == nil {
					s.startSession(w, login)
					sess, err = s.Identity.Authenticate(ctx, login.SessionToken)
				} else {
					s.setCookie(w, cookieDevice, "", -1, http.SameSiteLaxMode)
				}
			}
		}
		if err == nil {
			ctx = context.WithValue(ctx, keySession, &sess)
			r = r.WithContext(ctx)
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			r.Body = http.MaxBytesReader(w, r.Body, s.Cfg.MaxUploadBytes+64<<10)
			if !httpx.SameOrigin(r, s.Cfg.Origin()) {
				s.forbidden(w, r)
				return
			}
			if err == nil && !s.csrfExempt(r) {
				tok := r.Header.Get("X-CSRF-Token")
				if tok == "" {
					tok = r.FormValue("csrf")
				}
				if !httpx.ValidCSRF(sess.CSRFSecret, tok) {
					_ = audit.Record(ctx, s.Pool, audit.Event{FamilyID: sess.Principal.FamilyID, ActorID: sess.Principal.UserID,
						Action: "security.csrf_rejected", Outcome: audit.Denied})
					s.forbidden(w, r)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// csrfExempt lists unauthenticated authentication endpoints; they are protected by
// same-origin checks, SameSite cookies and single-use ceremony state.
func (s *Server) csrfExempt(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/v1/auth/login/begin", "/api/v1/auth/login/finish":
		return true
	}
	return false
}

func session(r *http.Request) *identity.Session {
	s, _ := r.Context().Value(keySession).(*identity.Session)
	return s
}

func principal(r *http.Request) (authz.Principal, bool) {
	if s := session(r); s != nil {
		return s.Principal, true
	}
	return authz.Principal{}, false
}

// requireAuth wraps handlers that need a signed-in user.
func (s *Server) requireAuth(h func(http.ResponseWriter, *http.Request, authz.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(r)
		if !ok {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				s.apiError(w, r, http.StatusUnauthorized, "unauthenticated")
				return
			}
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r, p)
	}
}

// rateLimit applies a per-IP limit to sensitive endpoints.
func (s *Server) rateLimit(name string, limit int, window time.Duration, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := name + ":" + httpx.ClientIP(r, s.Cfg.TrustProxy)
		if !s.Limiter.Allow(r.Context(), key, limit, window) {
			w.Header().Set("Retry-After", "60")
			if strings.HasPrefix(r.URL.Path, "/api/") {
				s.apiError(w, r, http.StatusTooManyRequests, "rate_limited")
				return
			}
			s.renderError(w, r, http.StatusTooManyRequests, "error.rate_limited")
			return
		}
		h(w, r)
	}
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

func (s *Server) forbidden(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.apiError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	s.renderError(w, r, http.StatusForbidden, "error.forbidden")
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.apiError(w, r, http.StatusNotFound, "not_found")
		return
	}
	s.renderError(w, r, http.StatusNotFound, "error.not_found")
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("request failed", "path", logPath(r.URL.Path), "error", err)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.apiError(w, r, http.StatusInternalServerError, "internal")
		return
	}
	s.renderError(w, r, http.StatusInternalServerError, "error.internal")
}

// handleErr maps domain errors to responses; it returns true if err was handled.
func (s *Server) handleErr(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, authz.ErrForbidden):
		s.forbidden(w, r)
	case isNotFound(err):
		s.notFound(w, r)
	default:
		s.serverError(w, r, err)
	}
	return true
}
