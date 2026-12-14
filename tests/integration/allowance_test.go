package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/testkit"
)

func allowanceSvc(e *testkit.Env, s services) *allowance.Service {
	return &allowance.Service{Pool: e.Pool, Ledger: s.ledger, Savings: s.savings, Clock: e.Clock}
}

func zurich(y int, m time.Month, d, h int) time.Time {
	l, _ := time.LoadLocation("Europe/Zurich")
	return time.Date(y, m, d, h, 0, 0, 0, l)
}

// Papa CHF 10 every Friday, Mama CHF 5 every Monday: CHF 15 per week, attributed separately.
func TestAllowanceTwoParents(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	a := allowanceSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	mama := e.AddParent(&fam, "Mama", child.UserID)
	papa := fam.Parent
	e.Clock.Set(zurich(2026, 3, 2, 9)) // Monday 09:00, after 06:00 payment time

	if _, err := a.Create(ctx, papa, child.UserID, allowance.Input{Name: "Sackgeld Papa", Amount: 1000, Recurrence: allowance.Weekly, Weekday: time.Friday, Start: allowance.D(2026, 3, 1)}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Create(ctx, mama, child.UserID, allowance.Input{Name: "Sackgeld Mama", Amount: 500, Recurrence: allowance.Weekly, Weekday: time.Monday, Start: allowance.D(2026, 3, 1)}); err != nil {
		t.Fatal(err)
	}
	next, err := a.Next(ctx, child, child.UserID)
	if err != nil || next == nil || next.Date != allowance.D(2026, 3, 2) || next.Amount != 500 {
		t.Fatalf("next %+v %v", next, err)
	}
	// Run one week of scheduler ticks without any user session.
	for day := 0; day < 7; day++ {
		if _, err := a.ProcessDue(ctx, 100); err != nil {
			t.Fatal(err)
		}
		e.Clock.Advance(24 * time.Hour)
	}
	b := e.Balances(fam, child.UserID)
	if b.Pocket != 1500 {
		t.Fatalf("pocket %d, want 1500", b.Pocket)
	}
	txs, _, _ := s.ledger.List(ctx, e.Pool, fam.ID, child.UserID, ledger.Filter{})
	actors := map[string]bool{}
	for _, x := range txs {
		actors[x.ActorName] = true
		if x.Origin != "system" {
			t.Fatal("allowance must be system origin")
		}
	}
	if !actors["Mama"] || !actors["Parent A"] {
		t.Fatalf("attribution missing: %v", actors)
	}
	e.Verify()
}

// Restart and retries must not duplicate payments; missed occurrences after downtime are recovered.
func TestAllowanceRecoveryAndIdempotency(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	a := allowanceSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	e.Clock.Set(zurich(2026, 3, 1, 12))
	rule, err := a.Create(ctx, fam.Parent, child.UserID, allowance.Input{Name: "Wochengeld", Amount: 1000, Recurrence: allowance.Weekly, Weekday: time.Friday, Start: allowance.D(2026, 3, 1)})
	if err != nil {
		t.Fatal(err)
	}
	// Downtime of five weeks: 5 Fridays missed (Mar 6, 13, 20, 27, Apr 3).
	e.Clock.Set(zurich(2026, 4, 5, 12))
	// Several concurrent scheduler instances (e.g. after restart) process the backlog.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.ProcessDue(ctx, 100); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	// Repeated runs (retries) change nothing.
	for i := 0; i < 3; i++ {
		if n, err := a.ProcessDue(ctx, 100); err != nil || n != 0 {
			t.Fatalf("rerun processed %d, %v", n, err)
		}
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 5000 {
		t.Fatalf("pocket %d, want 5000 (5 recovered occurrences)", b.Pocket)
	}
	var occ int
	_ = e.Pool.QueryRow(ctx, `SELECT count(*) FROM allowance_occurrences WHERE rule_id = $1 AND status = 'executed'`, rule).Scan(&occ)
	if occ != 5 {
		t.Fatalf("occurrences %d", occ)
	}
	// Effective dates equal the scheduled dates.
	txs, _, _ := s.ledger.List(ctx, e.Pool, fam.ID, child.UserID, ledger.Filter{})
	if txs[len(txs)-1].EffectiveDate.Format("2006-01-02") != "2026-03-06" {
		t.Fatalf("first effective date %v", txs[len(txs)-1].EffectiveDate)
	}
	// Simulate restoring an outdated rule row (next_date in the past): executed occurrences are not paid again.
	if _, err := e.Pool.Exec(ctx, `UPDATE allowance_rules SET next_date = '2026-03-06', next_due_at = '2026-03-06 05:00+00' WHERE id = $1`, rule); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ProcessDue(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 5000 {
		t.Fatalf("duplicate payment after state rewind: %d", b.Pocket)
	}
	e.Verify()
}

func TestAllowancePauseModifyEnd(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	a := allowanceSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	e.Clock.Set(zurich(2026, 3, 1, 12))
	rule, _ := a.Create(ctx, fam.Parent, child.UserID, allowance.Input{Name: "Monat", Amount: 2000, Recurrence: allowance.Monthly, DayOfMonth: 31, Start: allowance.D(2026, 3, 1)})
	e.Clock.Set(zurich(2026, 4, 1, 12))
	if _, err := a.ProcessDue(ctx, 10); err != nil { // pays Mar 31
		t.Fatal(err)
	}
	if err := a.SetPaused(ctx, fam.Parent, rule, true); err != nil {
		t.Fatal(err)
	}
	e.Clock.Set(zurich(2026, 6, 15, 12)) // April 30 and May 31 paused
	if n, _ := a.ProcessDue(ctx, 10); n != 0 {
		t.Fatalf("paused rule executed %d", n)
	}
	if err := a.SetPaused(ctx, fam.Parent, rule, false); err != nil {
		t.Fatal(err)
	}
	// Modify amount: applies to future only.
	if err := a.Update(ctx, fam.Parent, rule, allowance.Input{Name: "Monat", Amount: 2500, Recurrence: allowance.Monthly, DayOfMonth: 30, Start: allowance.D(2026, 3, 1)}); err != nil {
		t.Fatal(err)
	}
	e.Clock.Set(zurich(2026, 7, 1, 12))
	if _, err := a.ProcessDue(ctx, 10); err != nil { // June 30 at 2500
		t.Fatal(err)
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 4500 {
		t.Fatalf("pocket %d", b.Pocket)
	}
	if err := a.End(ctx, fam.Parent, rule); err != nil {
		t.Fatal(err)
	}
	e.Clock.Set(zurich(2026, 9, 1, 12))
	if n, _ := a.ProcessDue(ctx, 10); n != 0 {
		t.Fatal("ended rule executed")
	}
	hist, err := a.History(ctx, fam.Parent, rule)
	if err != nil || len(hist) < 5 {
		t.Fatalf("history %v %v", hist, err)
	}
	// Child cannot modify rules.
	if err := a.SetPaused(ctx, child, rule, true); err == nil {
		t.Fatal("child modified rule")
	}
	e.Verify()
}

func TestAllowanceAutoSavings(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	a := allowanceSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	e.Clock.Set(zurich(2026, 3, 1, 12))
	rule, _ := a.Create(ctx, fam.Parent, child.UserID, allowance.Input{Name: "Wochengeld", Amount: 1000, Recurrence: allowance.Weekly, Weekday: time.Friday, Start: allowance.D(2026, 3, 1)})
	bike, _ := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Velo", Target: 1000, Priority: 1})
	game, _ := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Spiel", Target: 5000, Priority: 2})
	if err := s.savings.SetAutoRule(ctx, child, bike, false, 400, rule); err != nil {
		t.Fatal(err)
	}
	if err := s.savings.SetAutoRule(ctx, child, game, true, 2000, rule); err != nil { // 20 % = CHF 2
		t.Fatal(err)
	}
	e.Clock.Set(zurich(2026, 3, 28, 12)) // 4 Fridays: Mar 6, 13, 20, 27
	if _, err := a.ProcessDue(ctx, 100); err != nil {
		t.Fatal(err)
	}
	gb, _ := s.savings.Get(ctx, child, bike)
	gg, _ := s.savings.Get(ctx, child, game)
	// Bike: 400+400+200 (stops at target CHF 10) = 1000; game: 4 x 200 = 800.
	if gb.Saved != 1000 || gb.State != savings.Achieved || gg.Saved != 800 {
		t.Fatalf("bike %d %s game %d", gb.Saved, gb.State, gg.Saved)
	}
	b := e.Balances(fam, child.UserID)
	if b.Total() != 4000 || b.Pocket != 2200 {
		t.Fatalf("total %d pocket %d", b.Total(), b.Pocket)
	}
	f, err := s.savings.Forecast(ctx, child, gg)
	if err != nil || f.Basis != "planned" || f.WeeklyRate != 200 || f.Weeks != 21 {
		t.Fatalf("forecast %+v %v", f, err)
	}
	e.Verify()
}

func TestAllowanceDSTWeek(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	a := allowanceSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	e.Clock.Set(zurich(2026, 3, 28, 12))
	if _, err := a.Create(ctx, fam.Parent, child.UserID, allowance.Input{Name: "So", Amount: 100, Recurrence: allowance.Weekly, Weekday: time.Sunday, Start: allowance.D(2026, 3, 28)}); err != nil {
		t.Fatal(err)
	}
	// 05:30 local on DST day: not yet due.
	e.Clock.Set(zurich(2026, 3, 29, 5).Add(30 * time.Minute))
	if n, _ := a.ProcessDue(ctx, 10); n != 0 {
		t.Fatal("executed before 06:00 local")
	}
	e.Clock.Set(zurich(2026, 3, 29, 6))
	if n, _ := a.ProcessDue(ctx, 10); n != 1 {
		t.Fatal("not executed at 06:00 local on DST day")
	}
	if err := a.SetPaused(ctx, fam.Parent, ids0(), true); !errors.Is(err, errNotFound()) {
		t.Fatalf("unknown rule: %v", err)
	}
}
