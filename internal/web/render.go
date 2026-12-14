package web

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/ledger"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/i18n"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/httpx"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	webassets "github.com/pblumer/sackgeld/web"
)

// Page is the data passed to every template.
type Page struct {
	s         *Server
	Title     string
	Locale    string
	Theme     string
	P         *authz.Principal
	CSRF      string
	Nav       string
	Child     *family.Member
	Children  []family.Member
	Unread    int
	Pending   int
	Flash     string
	FlashKind string
	Errors    map[string]string
	Form      url.Values
	Data      map[string]any
	Asset     string
	Today     time.Time
	Path      string
	Version   string
	DemoMode  bool
}

// T translates a key.
func (p *Page) T(key string, pairs ...any) string { return p.s.I18n.T(p.Locale, key, pairs...) }

// N translates a count-dependent key.
func (p *Page) N(key string, n int, pairs ...any) string {
	return p.s.I18n.N(p.Locale, key, n, pairs...)
}

// M formats money with currency.
func (p *Page) M(a money.Amount) string { return i18n.Money(a, p.Locale) }

// MS formats a signed wealth effect with explicit sign.
func (p *Page) MS(a money.Amount) string {
	switch {
	case a > 0:
		return "+ " + i18n.Money(a, p.Locale)
	case a < 0:
		return "− " + i18n.Money(-a, p.Locale)
	}
	return i18n.Money(0, p.Locale)
}

// MI formats an amount for input fields.
func (p *Page) MI(a money.Amount) string { return money.FormatInput(a) }

// D formats a date.
func (p *Page) D(t time.Time) string { return p.s.I18n.Date(t, p.Locale) }

// DL formats a long date without year.
func (p *Page) DL(t time.Time) string { return p.s.I18n.LongDate(t, p.Locale, false) }

// DLY formats a long date with year.
func (p *Page) DLY(t time.Time) string { return p.s.I18n.LongDate(t, p.Locale, true) }

// MY formats month and year.
func (p *Page) MY(t time.Time) string { return p.s.I18n.MonthYear(t, p.Locale) }

// DT formats a timestamp in the family time zone.
func (p *Page) DT(t time.Time) string { return p.s.I18n.DateTime(t, p.Locale, zurich()) }

// RelDay returns "today", "tomorrow" or a long date.
func (p *Page) RelDay(t time.Time) string {
	d := int(t.Sub(p.Today).Hours() / 24)
	switch d {
	case 0:
		return p.T("common.today")
	case 1:
		return p.T("common.tomorrow")
	}
	if d > 1 && d < 7 {
		return p.T("weekday." + fmt.Sprint(int(t.Weekday())))
	}
	return p.DL(t)
}

// ID formats a UUID.
func (p *Page) ID(u ids.UUID) string { return ids.String(u) }

// Err returns the translated error for a form field.
func (p *Page) Err(field string) string {
	if k, ok := p.Errors[field]; ok {
		return p.T(k)
	}
	return ""
}

// V returns a submitted form value.
func (p *Page) V(field string) string { return p.Form.Get(field) }

// Key returns a fresh idempotency key for a form.
func (p *Page) Key() string { return ids.Token(16) }

// ChildBase returns the URL prefix of the current child context.
func (p *Page) ChildBase() string {
	if p.Child == nil {
		return ""
	}
	return "/c/" + ids.String(p.Child.ID)
}

// IsParent reports whether the viewer is a parent.
func (p *Page) IsParent() bool { return p.P != nil && p.P.IsParent() }

// IsChild reports whether the viewer is a child.
func (p *Page) IsChild() bool { return p.P != nil && p.P.IsChild() }

func zurich() *time.Location {
	l, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return time.UTC
	}
	return l
}

var funcs = template.FuncMap{
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[fmt.Sprint(kv[i])] = kv[i+1]
		}
		return m
	},
	"list": func(v ...any) []any { return v },
	"add":  func(a, b int) int { return a + b },
	"pct": func(a, b money.Amount) int {
		if b <= 0 {
			return 0
		}
		v := int64(a) * 100 / int64(b)
		return int(min(max(v, 0), 100))
	},
	"neg":   func(a money.Amount) money.Amount { return -a },
	"sub":   func(a, b money.Amount) money.Amount { return max(a-b, 0) },
	"abs":   func(a money.Amount) money.Amount { return max(a, -a) },
	"pos":   func(a money.Amount) bool { return a > 0 },
	"isneg": func(a money.Amount) bool { return a < 0 },
	"str":   func(v any) string { return fmt.Sprint(v) },
	"eqs":   func(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) },
	"has": func(list []string, v string) bool {
		for _, x := range list {
			if x == v {
				return true
			}
		}
		return false
	},
	"uuid": func(u ids.UUID) string { return ids.String(u) },
	"deref": func(v any) any {
		switch x := v.(type) {
		case *time.Time:
			if x == nil {
				return time.Time{}
			}
			return *x
		case *money.Amount:
			if x == nil {
				return money.Amount(0)
			}
			return *x
		}
		return v
	},
	"safeURL": func(s string) template.URL {
		if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
			return template.URL(s)
		}
		return template.URL("#")
	},
}

func (s *Server) parseTemplates() error {
	s.pages = map[string]*template.Template{}
	tfs := webassets.Templates
	pages, err := fs.Glob(tfs, "templates/pages/*.html")
	if err != nil {
		return err
	}
	for _, pg := range pages {
		name := strings.TrimSuffix(path.Base(pg), ".html")
		t, err := template.New("base.html").Funcs(funcs).ParseFS(tfs, "templates/base.html", "templates/partials/*.html", pg)
		if err != nil {
			return fmt.Errorf("parse %s: %w", pg, err)
		}
		s.pages[name] = t
	}
	return nil
}

// page builds the common page context.
func (s *Server) page(r *http.Request, title, nav string) *Page {
	p := &Page{s: s, Title: title, Nav: nav, Data: map[string]any{}, Errors: map[string]string{}, Form: url.Values{},
		Asset: s.assetHash, Path: r.URL.Path, Version: Version, DemoMode: s.Cfg.DemoMode, Theme: "system"}
	p.Locale = i18n.FromAcceptLanguage(r.Header.Get("Accept-Language"))
	if l := s.cookie(r, cookieLocale); l != "" {
		p.Locale = i18n.Normalize(l)
	}
	p.Today = todayZurich(s.Clock.Now())
	if sess := session(r); sess != nil {
		pr := sess.Principal
		p.P = &pr
		p.Locale = i18n.Normalize(pr.Locale)
		p.Theme = pr.Theme
		p.CSRF = httpx.CSRFToken(sess.CSRFSecret)
		ctx := r.Context()
		p.Unread, _ = s.Notifications.Unread(ctx, pr)
		if pr.IsParent() {
			p.Pending, _ = s.Requests.PendingCount(ctx, pr)
		}
		p.Children, _ = s.Family.Children(ctx, pr)
	}
	return p
}

func todayZurich(now time.Time) time.Time {
	t := now.In(zurich())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

var flashRe = regexp.MustCompile(`^[a-z_.]{1,60}$`)

// flash sets a one-time success message (a translation key).
func (s *Server) flash(w http.ResponseWriter, key string) {
	s.setCookie(w, cookieFlash, key, time.Minute, http.SameSiteLaxMode)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, p *Page) {
	s.renderStatus(w, r, http.StatusOK, name, p)
}

func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, p *Page) {
	t, ok := s.pages[name]
	if !ok {
		s.Log.Error("unknown template", "name", name)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if f := s.cookie(r, cookieFlash); f != "" && flashRe.MatchString(f) {
		p.Flash = f
		if strings.HasPrefix(f, "error.") {
			p.FlashKind = "error"
		}
		s.setCookie(w, cookieFlash, "", -1, http.SameSiteLaxMode)
	}
	tmpl := "base.html"
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Boosted") != "true" && t.Lookup("fragment") != nil {
		tmpl = "fragment"
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, tmpl, p); err != nil {
		s.Log.Error("render", "template", name, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if p.P != nil {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("Vary", "HX-Request, Cookie")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, key string) {
	p := s.page(r, "error.title", "")
	p.Data["Message"] = key
	p.Data["Status"] = status
	s.renderStatus(w, r, status, "error", p)
}

func isNotFound(err error) bool { return errors.Is(err, db.ErrNotFound) }

// redirect performs a POST-redirect-GET, honouring HTMX requests.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", to)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// TitleText returns the translated title, or the title itself when it is not a key
// (for example a goal or child name).
func (p *Page) TitleText() string {
	if p.Title == "" {
		return "Sackgeld"
	}
	if p.s.I18n.Has(p.Locale, p.Title) {
		return p.T(p.Title)
	}
	return p.Title
}

// Cat returns the display label of a category.
func (p *Page) Cat(c categories.Category) string {
	return c.Label(func(k string) string { return p.T(k) })
}

// CatName returns the label of a category id using Data["Cats"].
func (p *Page) CatName(id ids.UUID) string {
	if m, ok := p.Data["Cats"].(map[ids.UUID]categories.Category); ok {
		if c, ok := m[id]; ok {
			return p.Cat(c)
		}
	}
	return ""
}

// TxIcon returns the icon for a transaction.
func (p *Page) TxIcon(t ledger.Transaction) string {
	if m, ok := p.Data["Cats"].(map[ids.UUID]categories.Category); ok && t.CategoryID.Valid {
		if c, ok := m[t.CategoryID]; ok {
			return c.Icon
		}
	}
	switch t.Type {
	case ledger.Allowance, ledger.ManualAllowance:
		return "calendar"
	case ledger.Gift:
		return "gift"
	case ledger.Reward:
		return "star"
	case ledger.Deposit, ledger.OpeningBalance, ledger.CashIncome:
		return "plus"
	case ledger.CashPayout, ledger.CashReturn:
		return "swap"
	case ledger.SavingsContribution, ledger.SavingsWithdrawal, ledger.SavingsGoalPurchase:
		return "piggy"
	case ledger.Refund, ledger.Reversal:
		return "undo"
	case ledger.CashAdjustment:
		return "scale"
	}
	return "receipt"
}

// AccountName returns the translated name of an account kind.
func (p *Page) AccountName(k ledger.AccountKind) string { return p.T("account." + string(k)) }
