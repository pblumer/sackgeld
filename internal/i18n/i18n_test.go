package i18n_test

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/pblumer/sackgeld/internal/i18n"
	"github.com/pblumer/sackgeld/internal/money"
	webassets "github.com/pblumer/sackgeld/web"
)

func load(t *testing.T) *i18n.Bundle {
	t.Helper()
	sub, err := fs.Sub(webassets.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(sub)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var placeholder = regexp.MustCompile(`\{[a-z_]+\}`)

func placeholders(s string) string {
	p := placeholder.FindAllString(s, -1)
	sort.Strings(p)
	return strings.Join(p, ",")
}

func TestLocalesAreComplete(t *testing.T) {
	b := load(t)
	de, en := b.Keys("de-CH"), b.Keys("en")
	if len(de) == 0 || strings.Join(de, "\n") != strings.Join(en, "\n") {
		t.Fatalf("de-CH and en key sets differ (%d vs %d keys)", len(de), len(en))
	}
	for _, k := range de {
		d, e := b.T("de-CH", k), b.T("en", k)
		if strings.Contains(d, "ß") {
			t.Errorf("%s: Swiss German must not use ß: %q", k, d)
		}
		if placeholders(d) != placeholders(e) {
			t.Errorf("%s: placeholders differ: %q vs %q", k, d, e)
		}
	}
}

func TestTranslate(t *testing.T) {
	b := load(t)
	if got := b.T("de-CH", "balance.free", "amount", "CHF 5.00"); got != "Frei verfügbar: CHF 5.00" {
		t.Fatalf("T = %q", got)
	}
	if got := b.N("en", "calculator.weeks", 1); got != "1 week" {
		t.Fatalf("N(1) = %q", got)
	}
	if got := b.N("de-CH", "calculator.weeks", 3); got != "3 Wochen" {
		t.Fatalf("N(3) = %q", got)
	}
	if got := b.T("en", "no.such.key"); got != "no.such.key" {
		t.Fatalf("missing key = %q", got)
	}
	if got := i18n.Money(money.Amount(123456), "de-CH"); got != "CHF 1’234.56" {
		t.Fatalf("Money de-CH = %q", got)
	}
	if got := i18n.Money(money.Amount(123456), "en"); got != "CHF 1,234.56" {
		t.Fatalf("Money en = %q", got)
	}
	d := time.Date(2026, 3, 7, 0, 0, 0, 0, time.UTC)
	if got := b.LongDate(d, "de-CH", true); !strings.Contains(got, "März") || !strings.Contains(got, "Samstag") {
		t.Fatalf("LongDate = %q", got)
	}
	for _, tc := range []struct{ header, want string }{{"en-US,en;q=0.9", "en"}, {"de-DE", "de-CH"}, {"fr-CH", "de-CH"}, {"", "de-CH"}} {
		if got := i18n.FromAcceptLanguage(tc.header); got != tc.want {
			t.Errorf("FromAcceptLanguage(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}
