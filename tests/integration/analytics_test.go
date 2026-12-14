package integration

import (
	"context"
	"testing"
	"time"

	"github.com/pblumer/sackgeld/internal/analytics"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/testkit"
)

// Analytics must reconcile with the ledger: transfers are neither income nor
// consumption, refunds reduce expenses, reversals cancel, adjustments are separate.
func TestAnalyticsReconcile(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	an := &analytics.Service{Pool: e.Pool}
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	p := fam.Parent
	k := testkit.Key
	_, _ = s.spending.Credit(ctx, p, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 10000, Description: "Gutschrift", IdempotencyKey: k()})
	_, _ = s.cash.Payout(ctx, p, cash.Entry{Child: child.UserID, Amount: 2000, Description: "Bar", IdempotencyKey: k()})
	_, _ = s.cash.Expense(ctx, child, cash.Entry{Child: child.UserID, Amount: 500, Description: "Glace", IdempotencyKey: k()})
	g, _ := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Velo", Target: 50000})
	_, _ = s.savings.Contribute(ctx, child, g, 3000, k())
	buy, _ := s.spending.Purchase(ctx, p, spending.Entry{Child: child.UserID, Amount: 1000, Description: "Buch", IdempotencyKey: k()})
	_, _ = s.spending.Refund(ctx, p, buy.ID, 400, "Teil", k())
	wrong, _ := s.spending.Credit(ctx, p, ledger.Gift, spending.Entry{Child: child.UserID, Amount: 700, Description: "falsch", IdempotencyKey: k()})
	_, _ = s.spending.Reverse(ctx, p, wrong.ID, "Fehler", k())
	_, _ = s.cash.Reconcile(ctx, child, child.UserID, 1500, 1400, "verloren", k())

	today := e.Clock.Now()
	rep, err := an.Compute(ctx, child, child.UserID, analytics.ResolvePeriod("month", today, time.Time{}, time.Time{}))
	if err != nil {
		t.Fatal(err)
	}
	sm := rep.Summary
	if sm.Income != 10000 {
		t.Errorf("income %d (gift reversal must cancel)", sm.Income)
	}
	if sm.Expenses != 500+1000-400 {
		t.Errorf("expenses %d (payout and savings must not count, refund reduces)", sm.Expenses)
	}
	if sm.Adjustments != -100 {
		t.Errorf("adjustments %d", sm.Adjustments)
	}
	if sm.SavedNet != 3000 || sm.SavingsRatio != 30 {
		t.Errorf("saved %d ratio %d", sm.SavedNet, sm.SavingsRatio)
	}
	b := e.Balances(fam, child.UserID)
	if sm.ClosingWealth != b.Total() || sm.Net != b.Total() {
		t.Errorf("closing %d net %d total %d", sm.ClosingWealth, sm.Net, b.Total())
	}
	if len(rep.Series) == 0 || rep.Series[len(rep.Series)-1].Wealth != b.Total() || rep.Series[len(rep.Series)-1].Saved != b.Savings {
		t.Errorf("series end mismatch: %+v", rep.Series)
	}
	var catSum int64
	for _, c := range rep.Categories {
		catSum += int64(c.Amount)
	}
	if catSum != int64(sm.Expenses) {
		t.Errorf("category sum %d != expenses %d", catSum, sm.Expenses)
	}
	e.Verify()
}
