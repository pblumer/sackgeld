package savings

import (
	"math"

	"github.com/pblumer/sackgeld/internal/money"
)

// AllocationInput is one automatic savings rule competing for an incoming payment.
type AllocationInput struct {
	// Percent: Value is in basis points of the incoming amount; otherwise fixed minor units.
	Percent bool
	Value   int64
	// Remaining is how much the goal still needs to reach its target (<= 0: reached).
	Remaining money.Amount
}

// ComputeAllocations distributes an incoming payment over automatic savings rules,
// which must already be in deterministic priority order. Rules:
//   - percentages are computed on the full incoming amount and rounded down;
//   - each allocation is capped by what the goal still needs (contributions stop at
//     the target, the surplus stays freely available);
//   - the sum never exceeds the incoming amount (later rules get what is left).
//
// The result never creates money: 0 <= sum(result) <= incoming.
func ComputeAllocations(incoming money.Amount, rules []AllocationInput) []money.Amount {
	out := make([]money.Amount, len(rules))
	if incoming <= 0 {
		return out
	}
	left := incoming
	for i, r := range rules {
		if left <= 0 {
			break
		}
		var want money.Amount
		if r.Percent {
			p, err := money.Percent(incoming, r.Value)
			if err != nil {
				continue
			}
			want = p
		} else {
			if r.Value <= 0 {
				continue
			}
			want = money.Amount(r.Value)
		}
		want = min(want, max(r.Remaining, 0), left)
		if want <= 0 {
			continue
		}
		out[i] = want
		left -= want
	}
	return out
}

// Forecast describes how long reaching a goal will take.
type Forecast struct {
	Saved     money.Amount
	Target    money.Amount
	Remaining money.Amount
	// PercentDone is the progress in whole percent (0..100), rounded down.
	PercentDone int
	// WeeklyRate is the expected contribution per week (0 when unknown).
	WeeklyRate money.Amount
	// Basis: "planned" (automatic savings rules), "history" (recent contributions) or "none".
	Basis string
	// Weeks is the estimated remaining duration in whole weeks (rounded up); -1 when unknown.
	Weeks   int
	Reached bool
}

// ComputeForecast computes progress and an estimate based on a weekly rate.
func ComputeForecast(saved, target, weeklyRate money.Amount, basis string) Forecast {
	f := Forecast{Saved: saved, Target: target, WeeklyRate: weeklyRate, Basis: basis, Weeks: -1}
	if target > 0 {
		pct := int64(saved) * 100 / int64(target)
		f.PercentDone = int(min(max(pct, 0), 100))
	}
	f.Remaining = max(target-saved, 0)
	if f.Remaining == 0 {
		f.Reached, f.Weeks, f.PercentDone = true, 0, 100
		return f
	}
	if weeklyRate <= 0 {
		f.Basis = "none"
		return f
	}
	f.Weeks = int((int64(f.Remaining) + int64(weeklyRate) - 1) / int64(weeklyRate))
	return f
}

// WeeklyEquivalent converts a per-occurrence amount of a recurrence into a weekly rate
// (monthly: 12 payments per 52 weeks), rounded down.
func WeeklyEquivalent(amount money.Amount, recurrence string) money.Amount {
	switch recurrence {
	case "weekly":
		return amount
	case "biweekly":
		return amount / 2
	case "monthly":
		return money.Amount(int64(amount) * 12 / 52)
	}
	return 0
}

// Simulation is the result of the savings calculator. It never changes data.
type Simulation struct {
	Target       money.Amount
	Saved        money.Amount
	WeeklySaving money.Amount
	WeeklyIncome money.Amount
	WeeklyFree   money.Amount
	Weeks        int
	Feasible     bool
}

// Simulate computes the time to reach target when saving weeklySaving per week,
// or percent (basis points) of weeklyIncome when weeklySaving is zero.
func Simulate(target, saved, weeklyIncome, weeklySaving money.Amount, percentBP int64) Simulation {
	s := Simulation{Target: max(target, 0), Saved: max(saved, 0), WeeklyIncome: max(weeklyIncome, 0)}
	if weeklySaving <= 0 && percentBP > 0 {
		p, err := money.Percent(s.WeeklyIncome, min(percentBP, 10000))
		if err == nil {
			weeklySaving = p
		}
	}
	s.WeeklySaving = max(weeklySaving, 0)
	s.WeeklyFree = max(s.WeeklyIncome-s.WeeklySaving, 0)
	remaining := s.Target - s.Saved
	if remaining <= 0 {
		s.Feasible = true
		return s
	}
	if s.WeeklySaving <= 0 {
		s.Weeks = -1
		return s
	}
	w := (int64(remaining) + int64(s.WeeklySaving) - 1) / int64(s.WeeklySaving)
	if w > math.MaxInt32 {
		w = math.MaxInt32
	}
	s.Weeks, s.Feasible = int(w), true
	return s
}
