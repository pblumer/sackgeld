// Package allowance implements recurring pocket money rules and the durable,
// database-backed scheduler that executes them.
package allowance

import (
	"errors"
	"time"
)

// Recurrence of a pocket money rule.
type Recurrence string

const (
	Weekly   Recurrence = "weekly"
	Biweekly Recurrence = "biweekly"
	Monthly  Recurrence = "monthly"
)

// PaymentHour is the local hour at which an occurrence becomes due. 06:00 exists on
// every calendar day in all time zones with daylight saving transitions at night,
// so the due instant is always well defined.
const PaymentHour = 6

// Date is a civil calendar date represented as midnight UTC.
type Date = time.Time

// D constructs a civil date.
func D(y int, m time.Month, d int) Date { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// ToDate truncates t (interpreted in loc) to its civil date.
func ToDate(t time.Time, loc *time.Location) Date {
	t = t.In(loc)
	return D(t.Year(), t.Month(), t.Day())
}

// Schedule is the calendar definition of a rule.
type Schedule struct {
	Recurrence Recurrence
	Weekday    time.Weekday // weekly and biweekly
	DayOfMonth int          // monthly: 1..31; days beyond the month's length fall on its last day
	Start      Date
	End        *Date // inclusive
}

// ErrInvalidSchedule is returned for inconsistent schedules.
var ErrInvalidSchedule = errors.New("invalid schedule")

// Validate checks the schedule.
func (s Schedule) Validate() error {
	switch s.Recurrence {
	case Weekly, Biweekly:
		if s.Weekday < time.Sunday || s.Weekday > time.Saturday {
			return ErrInvalidSchedule
		}
	case Monthly:
		if s.DayOfMonth < 1 || s.DayOfMonth > 31 {
			return ErrInvalidSchedule
		}
	default:
		return ErrInvalidSchedule
	}
	if s.Start.IsZero() || (s.End != nil && s.End.Before(s.Start)) {
		return ErrInvalidSchedule
	}
	return nil
}

func daysIn(y int, m time.Month) int { return D(y, m+1, 0).Day() }

func addDays(d Date, n int) Date { return d.AddDate(0, 0, n) }

func daysBetween(a, b Date) int { return int(b.Sub(a).Hours() / 24) }

// anchor is the first weekly/biweekly occurrence on or after the start date.
func (s Schedule) anchor() Date {
	off := (int(s.Weekday) - int(s.Start.Weekday()) + 7) % 7
	return addDays(s.Start, off)
}

// OnOrAfter returns the first occurrence on or after d, or false if the schedule
// has ended before that.
func (s Schedule) OnOrAfter(d Date) (Date, bool) {
	if d.Before(s.Start) {
		d = s.Start
	}
	var next Date
	switch s.Recurrence {
	case Weekly, Biweekly:
		a := s.anchor()
		step := 7
		if s.Recurrence == Biweekly {
			step = 14
		}
		if !d.After(a) {
			next = a
		} else {
			k := (daysBetween(a, d) + step - 1) / step
			next = addDays(a, k*step)
		}
	case Monthly:
		y, m := d.Year(), d.Month()
		for i := 0; i < 3; i++ {
			day := min(s.DayOfMonth, daysIn(y, m))
			c := D(y, m, day)
			if !c.Before(d) {
				next = c
				break
			}
			m++
			if m > 12 {
				m, y = 1, y+1
			}
		}
	default:
		return Date{}, false
	}
	if s.End != nil && next.After(*s.End) {
		return Date{}, false
	}
	return next, true
}

// After returns the first occurrence strictly after d.
func (s Schedule) After(d Date) (Date, bool) { return s.OnOrAfter(addDays(d, 1)) }

// Between lists occurrences in [from, to], bounded by limit.
func (s Schedule) Between(from, to Date, limit int) []Date {
	var out []Date
	d, ok := s.OnOrAfter(from)
	for ok && !d.After(to) && len(out) < limit {
		out = append(out, d)
		d, ok = s.After(d)
	}
	return out
}

// DueAt returns the instant at which the occurrence on date d becomes due in loc.
func DueAt(d Date, loc *time.Location) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), PaymentHour, 0, 0, 0, loc)
}

// Later returns the later of two dates.
func Later(a, b Date) Date {
	if a.After(b) {
		return a
	}
	return b
}
