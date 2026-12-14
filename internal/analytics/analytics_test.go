package analytics

import (
	"testing"
	"time"
)

func TestResolvePeriod(t *testing.T) {
	today := time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC) // Thursday
	cases := []struct {
		key      string
		from, to string
	}{
		{"week", "2026-03-09", "2026-03-12"},
		{"month", "2026-03-01", "2026-03-12"},
		{"prev_month", "2026-02-01", "2026-02-28"},
		{"year", "2026-01-01", "2026-03-12"},
		{"bogus", "2026-03-01", "2026-03-12"},
	}
	for _, c := range cases {
		p := ResolvePeriod(c.key, today, time.Time{}, time.Time{})
		if p.From.Format("2006-01-02") != c.from || p.To.Format("2006-01-02") != c.to {
			t.Errorf("%s: %v..%v", c.key, p.From, p.To)
		}
	}
	// Custom: invalid range falls back to month.
	p := ResolvePeriod("custom", today, time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	if p.Key != "month" {
		t.Fatal("invalid custom range accepted")
	}
	p = ResolvePeriod("custom", today, time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if p.Key != "custom" {
		t.Fatal("custom range rejected")
	}
	// Sunday belongs to the week started on Monday.
	p = ResolvePeriod("week", time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), time.Time{}, time.Time{})
	if p.From.Format("2006-01-02") != "2026-03-09" {
		t.Fatalf("sunday week %v", p.From)
	}
}
