// Package i18n provides translations (de-CH, en) and locale-aware formatting of
// amounts and dates. UI strings live in web/locales/<lang>.json.
package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/money"
)

// Supported locales; the first is the default.
var Supported = []string{"de-CH", "en"}

// Bundle holds all translations.
type Bundle struct {
	msgs map[string]map[string]string
}

// Load reads <locale>.json files from fsys.
func Load(fsys fs.FS) (*Bundle, error) {
	b := &Bundle{msgs: map[string]map[string]string{}}
	for _, l := range Supported {
		data, err := fs.ReadFile(fsys, l+".json")
		if err != nil {
			return nil, err
		}
		m := map[string]string{}
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("locale %s: %w", l, err)
		}
		b.msgs[l] = m
	}
	return b, nil
}

// Normalize maps an arbitrary language tag to a supported locale.
func Normalize(l string) string {
	l = strings.ToLower(strings.TrimSpace(l))
	if strings.HasPrefix(l, "en") {
		return "en"
	}
	return "de-CH"
}

// FromAcceptLanguage picks a supported locale from an Accept-Language header.
func FromAcceptLanguage(h string) string {
	for _, part := range strings.Split(h, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.Split(part, ";")[0]))
		if strings.HasPrefix(tag, "de") {
			return "de-CH"
		}
		if strings.HasPrefix(tag, "en") {
			return "en"
		}
	}
	return "de-CH"
}

// Has reports whether key exists for the locale.
func (b *Bundle) Has(locale, key string) bool {
	_, ok := b.msgs[Normalize(locale)][key]
	return ok
}

// Keys returns the sorted keys of a locale.
func (b *Bundle) Keys(locale string) []string {
	var out []string
	for k := range b.msgs[locale] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// T translates key and replaces {name} placeholders from pairs (name, value, ...).
func (b *Bundle) T(locale, key string, pairs ...any) string {
	s, ok := b.msgs[Normalize(locale)][key]
	if !ok {
		if s, ok = b.msgs["de-CH"][key]; !ok {
			return key
		}
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, "{"+fmt.Sprint(pairs[i])+"}", fmt.Sprint(pairs[i+1]))
	}
	return s
}

// N translates a count-dependent key using key_one / key_other and {n}.
func (b *Bundle) N(locale, key string, n int, pairs ...any) string {
	k := key + "_other"
	if n == 1 {
		k = key + "_one"
	}
	return b.T(locale, k, append([]any{"n", n}, pairs...)...)
}

// Money formats an amount with currency, e.g. "CHF 1’234.50".
func Money(a money.Amount, locale string) string {
	return "CHF " + money.Format(a, Normalize(locale))
}

// Date formats a civil date in the locale's short form.
func (b *Bundle) Date(t time.Time, locale string) string {
	if Normalize(locale) == "en" {
		return t.Format("2 Jan 2006")
	}
	return t.Format("02.01.2006")
}

// LongDate formats a date with weekday and month name, e.g. "Freitag, 6. März".
func (b *Bundle) LongDate(t time.Time, locale string, withYear bool) string {
	wd := b.T(locale, "weekday."+strconv.Itoa(int(t.Weekday())))
	mo := b.T(locale, "month."+strconv.Itoa(int(t.Month())))
	if Normalize(locale) == "en" {
		s := fmt.Sprintf("%s, %d %s", wd, t.Day(), mo)
		if withYear {
			s += " " + strconv.Itoa(t.Year())
		}
		return s
	}
	s := fmt.Sprintf("%s, %d. %s", wd, t.Day(), mo)
	if withYear {
		s += " " + strconv.Itoa(t.Year())
	}
	return s
}

// MonthYear formats "März 2027" / "March 2027".
func (b *Bundle) MonthYear(t time.Time, locale string) string {
	return b.T(locale, "month."+strconv.Itoa(int(t.Month()))) + " " + strconv.Itoa(t.Year())
}

// DateTime formats a timestamp in the given location.
func (b *Bundle) DateTime(t time.Time, locale string, loc *time.Location) string {
	t = t.In(loc)
	if Normalize(locale) == "en" {
		return t.Format("2 Jan 2006, 15:04")
	}
	return t.Format("02.01.2006, 15:04")
}
