// Package analytics derives age-appropriate financial insights from the ledger.
//
// All figures are computed from ledger postings to the child's asset accounts, so
// they reconcile with balances by construction: internal transfers (cash payouts,
// savings contributions) have a wealth delta of zero and are never counted as
// income or consumption; refunds reduce expenses; reversals inherit the original
// classification and cancel it; reconciliation adjustments are reported separately.
package analytics

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Period is a reporting period of civil dates (inclusive).
type Period struct {
	Key  string
	From time.Time
	To   time.Time
}

// ResolvePeriod computes the period for a key relative to today.
// Keys: week, month, prev_month, year, all, custom.
func ResolvePeriod(key string, today time.Time, from, to time.Time) Period {
	d := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	switch key {
	case "week":
		off := (int(d.Weekday()) + 6) % 7 // weeks start on Monday
		return Period{key, d.AddDate(0, 0, -off), d}
	case "prev_month":
		first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
		return Period{key, first.AddDate(0, -1, 0), first.AddDate(0, 0, -1)}
	case "year":
		return Period{key, time.Date(d.Year(), 1, 1, 0, 0, 0, 0, time.UTC), d}
	case "all":
		return Period{key, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), d}
	case "custom":
		if !from.IsZero() && !to.IsZero() && !to.Before(from) && to.Sub(from) < 20*366*24*time.Hour {
			return Period{key, from, to}
		}
	}
	return Period{"month", time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC), d}
}

// Summary aggregates a period.
type Summary struct {
	Income      money.Amount
	Expenses    money.Amount
	Adjustments money.Amount
	Net         money.Amount
	// SavedNet is the net amount moved into savings pots in the period (transfers).
	SavedNet money.Amount
	// SavingsRatio in percent of income (0 when no income).
	SavingsRatio  int
	OpeningWealth money.Amount
	ClosingWealth money.Amount
}

// Slice is a labelled amount (category or income source).
type Slice struct {
	Key    string
	ID     ids.UUID
	Amount money.Amount
	Icon   string
	Name   string
}

// Point is one point of a time series.
type Point struct {
	Date   time.Time
	Wealth money.Amount
	Saved  money.Amount
}

// Report is the full analytics result.
type Report struct {
	Period     Period
	Summary    Summary
	Categories []Slice
	Sources    []Slice
	Series     []Point
	// Spending per bucket (week or month) for the spending history chart.
	Spending []Point
}

// Service computes analytics.
type Service struct {
	Pool *pgxpool.Pool
}

// wealthCTE computes per-transaction wealth delta (postings to the child's asset
// accounts) and savings delta.
const wealthCTE = `WITH d AS (
	SELECT t.id, t.type, t.classification, t.effective_date, t.category_id, t.actor_id,
	       sum(p.amount) AS delta,
	       sum(p.amount) FILTER (WHERE a.kind = 'savings') AS sdelta
	FROM ledger_transactions t
	JOIN ledger_postings p ON p.transaction_id = t.id
	JOIN accounts a ON a.id = p.account_id AND a.child_id = t.child_id
	WHERE t.family_id = $1 AND t.child_id = $2
	GROUP BY t.id)`

// Compute builds the report for a child and period.
func (s *Service) Compute(ctx context.Context, p authz.Principal, child ids.UUID, per Period) (Report, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return Report{}, err
	}
	r := Report{Period: per}
	sum := &r.Summary
	err := s.Pool.QueryRow(ctx, wealthCTE+`
		SELECT coalesce(sum(delta) FILTER (WHERE classification = 'income' AND effective_date BETWEEN $3 AND $4), 0),
		       coalesce(-sum(delta) FILTER (WHERE classification = 'expense' AND effective_date BETWEEN $3 AND $4), 0),
		       coalesce(sum(delta) FILTER (WHERE classification = 'adjustment' AND effective_date BETWEEN $3 AND $4), 0),
		       coalesce(sum(coalesce(sdelta, 0)) FILTER (WHERE classification = 'transfer' AND effective_date BETWEEN $3 AND $4), 0),
		       coalesce(sum(delta) FILTER (WHERE effective_date < $3), 0),
		       coalesce(sum(delta) FILTER (WHERE effective_date <= $4), 0)
		FROM d`, p.FamilyID, child, per.From, per.To).
		Scan(&sum.Income, &sum.Expenses, &sum.Adjustments, &sum.SavedNet, &sum.OpeningWealth, &sum.ClosingWealth)
	if err != nil {
		return r, err
	}
	sum.Net = sum.Income - sum.Expenses + sum.Adjustments
	if sum.Income > 0 && sum.SavedNet > 0 {
		sum.SavingsRatio = int(min(int64(sum.SavedNet)*100/int64(sum.Income), 100))
	}

	rows, err := s.Pool.Query(ctx, wealthCTE+`
		SELECT d.category_id, coalesce(c.builtin_key, ''), coalesce(c.name, ''), coalesce(c.icon, 'tag'), -sum(d.delta)
		FROM d LEFT JOIN categories c ON c.id = d.category_id
		WHERE d.classification = 'expense' AND d.effective_date BETWEEN $3 AND $4
		GROUP BY d.category_id, c.builtin_key, c.name, c.icon HAVING sum(d.delta) < 0 ORDER BY -sum(d.delta) DESC`,
		p.FamilyID, child, per.From, per.To)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var sl Slice
		if err := rows.Scan(&sl.ID, &sl.Key, &sl.Name, &sl.Icon, &sl.Amount); err != nil {
			rows.Close()
			return r, err
		}
		r.Categories = append(r.Categories, sl)
	}
	rows.Close()

	rows, err = s.Pool.Query(ctx, wealthCTE+`
		SELECT CASE WHEN d.type = 'reversal' THEN coalesce(o.type, 'reversal') ELSE d.type END AS src, sum(d.delta)
		FROM d LEFT JOIN ledger_transactions o ON o.id = (SELECT original_id FROM ledger_transactions WHERE id = d.id)
		WHERE d.classification = 'income' AND d.effective_date BETWEEN $3 AND $4
		GROUP BY 1 HAVING sum(d.delta) > 0 ORDER BY 2 DESC`, p.FamilyID, child, per.From, per.To)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var sl Slice
		if err := rows.Scan(&sl.Key, &sl.Amount); err != nil {
			rows.Close()
			return r, err
		}
		r.Sources = append(r.Sources, sl)
	}
	rows.Close()

	// Wealth and savings series, bucketed by day, week or month depending on the range.
	bucket := "day"
	from := per.From
	if per.Key == "all" {
		var first *time.Time
		_ = s.Pool.QueryRow(ctx, `SELECT min(effective_date) FROM ledger_transactions WHERE family_id = $1 AND child_id = $2`, p.FamilyID, child).Scan(&first)
		if first != nil && first.After(from) {
			from = *first
		}
	}
	days := int(per.To.Sub(from).Hours() / 24)
	if days > 120 {
		bucket = "week"
	}
	if days > 730 {
		bucket = "month"
	}
	rows, err = s.Pool.Query(ctx, wealthCTE+`, b AS (
			SELECT generate_series(date_trunc($5, $3::date), date_trunc($5, $4::date), ('1 ' || $5)::interval)::date AS bucket)
		SELECT b.bucket,
		       coalesce((SELECT sum(delta) FROM d WHERE d.effective_date < b.bucket + ('1 ' || $5)::interval), 0),
		       coalesce((SELECT sum(coalesce(sdelta,0)) FROM d WHERE d.effective_date < b.bucket + ('1 ' || $5)::interval), 0),
		       coalesce((SELECT -sum(delta) FROM d WHERE d.classification = 'expense' AND d.effective_date >= b.bucket
		                 AND d.effective_date < b.bucket + ('1 ' || $5)::interval), 0)
		FROM b ORDER BY b.bucket`, p.FamilyID, child, from, per.To, bucket)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var pt Point
		var spent money.Amount
		if err := rows.Scan(&pt.Date, &pt.Wealth, &pt.Saved, &spent); err != nil {
			rows.Close()
			return r, err
		}
		r.Series = append(r.Series, pt)
		r.Spending = append(r.Spending, Point{Date: pt.Date, Wealth: spent})
	}
	rows.Close()
	return r, rows.Err()
}

// WeekSpending returns the expenses of the current week (Monday..today).
func (s *Service) WeekSpending(ctx context.Context, p authz.Principal, child ids.UUID, today time.Time) (money.Amount, error) {
	rep, err := s.Compute(ctx, p, child, ResolvePeriod("week", today, time.Time{}, time.Time{}))
	return rep.Summary.Expenses, err
}
