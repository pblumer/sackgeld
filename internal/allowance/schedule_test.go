package allowance

import (
	"testing"
	"time"
)

func ds(dates []Date) []string {
	var out []string
	for _, d := range dates {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func eq(t *testing.T, name string, got []Date, want ...string) {
	t.Helper()
	g := ds(got)
	if len(g) != len(want) {
		t.Fatalf("%s: got %v want %v", name, g, want)
	}
	for i := range g {
		if g[i] != want[i] {
			t.Fatalf("%s: got %v want %v", name, g, want)
		}
	}
}

func TestWeekly(t *testing.T) {
	// Papa: every Friday from Wed 2026-03-04.
	s := Schedule{Recurrence: Weekly, Weekday: time.Friday, Start: D(2026, 3, 4)}
	eq(t, "weekly", s.Between(D(2026, 3, 1), D(2026, 3, 31), 10), "2026-03-06", "2026-03-13", "2026-03-20", "2026-03-27")
	// Start on the weekday itself.
	s = Schedule{Recurrence: Weekly, Weekday: time.Monday, Start: D(2026, 3, 2)}
	eq(t, "weekly start", s.Between(D(2026, 3, 1), D(2026, 3, 16), 10), "2026-03-02", "2026-03-09", "2026-03-16")
}

func TestBiweekly(t *testing.T) {
	s := Schedule{Recurrence: Biweekly, Weekday: time.Friday, Start: D(2026, 3, 4)}
	eq(t, "biweekly", s.Between(D(2026, 3, 1), D(2026, 4, 30), 10), "2026-03-06", "2026-03-20", "2026-04-03", "2026-04-17")
	// Querying from the middle keeps the phase anchored on the start.
	eq(t, "biweekly phase", s.Between(D(2026, 3, 10), D(2026, 4, 5), 10), "2026-03-20", "2026-04-03")
}

func TestMonthlyMonthEnd(t *testing.T) {
	s := Schedule{Recurrence: Monthly, DayOfMonth: 31, Start: D(2026, 1, 1)}
	eq(t, "month end", s.Between(D(2026, 1, 1), D(2026, 6, 30), 10),
		"2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31", "2026-06-30")
	// Leap year February.
	s = Schedule{Recurrence: Monthly, DayOfMonth: 30, Start: D(2028, 1, 15)}
	eq(t, "leap", s.Between(D(2028, 1, 1), D(2028, 3, 31), 10), "2028-01-30", "2028-02-29", "2028-03-30")
	s = Schedule{Recurrence: Monthly, DayOfMonth: 29, Start: D(2027, 1, 1)}
	eq(t, "non-leap", s.Between(D(2027, 1, 1), D(2027, 3, 31), 10), "2027-01-29", "2027-02-28", "2027-03-29")
	// Start after the day in the start month.
	s = Schedule{Recurrence: Monthly, DayOfMonth: 1, Start: D(2026, 3, 2)}
	eq(t, "monthly start", s.Between(D(2026, 1, 1), D(2026, 5, 1), 10), "2026-04-01", "2026-05-01")
	// Year boundary.
	s = Schedule{Recurrence: Monthly, DayOfMonth: 15, Start: D(2026, 12, 20)}
	eq(t, "year", s.Between(D(2026, 12, 1), D(2027, 2, 28), 10), "2027-01-15", "2027-02-15")
}

func TestEndDate(t *testing.T) {
	end := D(2026, 3, 20)
	s := Schedule{Recurrence: Weekly, Weekday: time.Friday, Start: D(2026, 3, 1), End: &end}
	eq(t, "end inclusive", s.Between(D(2026, 3, 1), D(2026, 12, 31), 10), "2026-03-06", "2026-03-13", "2026-03-20")
	if _, ok := s.After(end); ok {
		t.Fatal("expected no occurrence after end")
	}
}

func TestValidate(t *testing.T) {
	bad := []Schedule{
		{Recurrence: "daily", Start: D(2026, 1, 1)},
		{Recurrence: Monthly, DayOfMonth: 0, Start: D(2026, 1, 1)},
		{Recurrence: Monthly, DayOfMonth: 32, Start: D(2026, 1, 1)},
		{Recurrence: Weekly, Weekday: 9, Start: D(2026, 1, 1)},
		{Recurrence: Weekly, Weekday: 1},
	}
	end := D(2025, 1, 1)
	bad = append(bad, Schedule{Recurrence: Weekly, Weekday: 1, Start: D(2026, 1, 1), End: &end})
	for i, s := range bad {
		if s.Validate() == nil {
			t.Errorf("case %d should be invalid", i)
		}
	}
}

func TestDueAtDaylightSaving(t *testing.T) {
	zrh, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	// Spring forward: 2026-03-29 02:00 -> 03:00; 06:00 local is 04:00 UTC.
	if got := DueAt(D(2026, 3, 29), zrh).UTC(); got != time.Date(2026, 3, 29, 4, 0, 0, 0, time.UTC) {
		t.Fatalf("spring: %v", got)
	}
	// Day before: 06:00 CET is 05:00 UTC.
	if got := DueAt(D(2026, 3, 28), zrh).UTC(); got != time.Date(2026, 3, 28, 5, 0, 0, 0, time.UTC) {
		t.Fatalf("before spring: %v", got)
	}
	// Fall back: 2026-10-25 03:00 -> 02:00; 06:00 CET = 05:00 UTC.
	if got := DueAt(D(2026, 10, 25), zrh).UTC(); got != time.Date(2026, 10, 25, 5, 0, 0, 0, time.UTC) {
		t.Fatalf("fall: %v", got)
	}
	// Weekly schedule across DST keeps the calendar weekday (not 7*24h).
	s := Schedule{Recurrence: Weekly, Weekday: time.Sunday, Start: D(2026, 3, 22)}
	eq(t, "dst weekly", s.Between(D(2026, 3, 22), D(2026, 4, 5), 10), "2026-03-22", "2026-03-29", "2026-04-05")
	// ToDate in time zone: 23:30 UTC on 2026-03-01 is already 2026-03-02 in Zurich.
	if d := ToDate(time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC), zrh); d != D(2026, 3, 2) {
		t.Fatalf("ToDate %v", d)
	}
}

func TestScheduleProperties(t *testing.T) {
	for _, rec := range []Recurrence{Weekly, Biweekly, Monthly} {
		for start := D(2024, 1, 1); start.Before(D(2025, 1, 1)); start = addDays(start, 11) {
			s := Schedule{Recurrence: rec, Weekday: time.Weekday(start.Day() % 7), DayOfMonth: start.Day()%31 + 1, Start: start}
			occ := s.Between(start, D(2026, 1, 1), 1000)
			for i := 1; i < len(occ); i++ {
				if !occ[i].After(occ[i-1]) {
					t.Fatalf("non-increasing %v", ds(occ))
				}
				if rec != Monthly && occ[i].Weekday() != s.Weekday {
					t.Fatalf("wrong weekday")
				}
				if rec == Monthly && occ[i].Month() == occ[i-1].Month() {
					t.Fatalf("two monthly occurrences in one month")
				}
			}
			if len(occ) > 0 && occ[0].Before(start) {
				t.Fatal("occurrence before start")
			}
		}
	}
}
