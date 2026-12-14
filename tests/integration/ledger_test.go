package integration

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/testkit"
)

type services struct {
	ledger   *ledger.Service
	cash     *cash.Service
	spending *spending.Service
	savings  *savings.Service
}

func newServices(e *testkit.Env) services {
	l := ledger.New(e.Clock)
	return services{
		ledger:   l,
		cash:     &cash.Service{Pool: e.Pool, Ledger: l},
		spending: &spending.Service{Pool: e.Pool, Ledger: l},
		savings:  &savings.Service{Pool: e.Pool, Ledger: l, Clock: e.Clock},
	}
}

func expect(t *testing.T, b ledger.Balances, pocket, cashBal, sav, total, free money.Amount) {
	t.Helper()
	if b.Pocket != pocket || b.Cash != cashBal || b.Savings != sav || b.Total() != total || b.Free() != free {
		t.Fatalf("balances pocket=%d cash=%d savings=%d total=%d free=%d; want %d %d %d %d %d",
			b.Pocket, b.Cash, b.Savings, b.Total(), b.Free(), pocket, cashBal, sav, total, free)
	}
}

// TestReferenceScenario is the mandatory acceptance scenario of the beta mandate (section 5.3).
func TestReferenceScenario(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("Muster")
	child := e.Child(&fam, "Lena")
	parent := fam.Parent
	C := testkit.CHF

	// Initial state: pocket CHF 100.
	if _, err := s.spending.OpeningBalance(ctx, parent, spending.Entry{Child: child.UserID, Amount: C(100), Description: "Startguthaben", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	expect(t, e.Balances(fam, child.UserID), C(100), 0, 0, C(100), C(100))

	// Child receives CHF 20 in physical cash.
	if _, err := s.cash.Payout(ctx, parent, cash.Entry{Child: child.UserID, Amount: C(20), Description: "Bargeld", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	expect(t, e.Balances(fam, child.UserID), C(80), C(20), 0, C(100), C(100))

	// Child buys something for CHF 5 in cash.
	if _, err := s.cash.Expense(ctx, child, cash.Entry{Child: child.UserID, Amount: C(5), Description: "Glace", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	expect(t, e.Balances(fam, child.UserID), C(80), C(15), 0, C(95), C(95))

	// Child transfers CHF 30 to a savings goal.
	goal, err := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Gaming Headset", Target: C(120)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.savings.Contribute(ctx, child, goal, C(30), testkit.Key()); err != nil {
		t.Fatal(err)
	}
	expect(t, e.Balances(fam, child.UserID), C(50), C(15), C(30), C(95), C(65))

	// Parent purchases an item for CHF 10 on behalf of the child.
	if _, err := s.spending.Purchase(ctx, parent, spending.Entry{Child: child.UserID, Amount: C(10), Description: "Buch", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	expect(t, e.Balances(fam, child.UserID), C(40), C(15), C(30), C(85), C(55))

	// Transaction history reflects the scenario: wealth deltas reconcile with balances.
	txs, _, err := s.ledger.List(ctx, e.Pool, fam.ID, child.UserID, ledger.Filter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	var wealth money.Amount
	for _, tx := range txs {
		wealth += tx.WealthDelta
	}
	if wealth != C(85) || len(txs) != 5 {
		t.Fatalf("history wealth=%d count=%d", wealth, len(txs))
	}
	e.Verify()
}

func TestChildCannotOverdraw(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	if _, err := s.cash.Expense(ctx, child, cash.Entry{Child: child.UserID, Amount: 100, Description: "x", IdempotencyKey: testkit.Key()}); !errors.Is(err, ledger.ErrInsufficientFunds) {
		t.Fatalf("want insufficient funds, got %v", err)
	}
	if _, err := s.spending.Purchase(ctx, fam.Parent, spending.Entry{Child: child.UserID, Amount: 1, Description: "x", IdempotencyKey: testkit.Key()}); !errors.Is(err, ledger.ErrInsufficientFunds) {
		t.Fatalf("want insufficient funds, got %v", err)
	}
	e.Verify()
}

func TestIdempotency(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	key := testkit.Key()
	for i := 0; i < 3; i++ {
		if _, err := s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 500, Description: "Einzahlung", IdempotencyKey: key}); err != nil {
			t.Fatal(err)
		}
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 500 {
		t.Fatalf("idempotency violated: %d", b.Pocket)
	}
	// Same key, different amount: conflict, nothing posted.
	if _, err := s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 700, Description: "Einzahlung", IdempotencyKey: key}); !errors.Is(err, ledger.ErrIdempotencyConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
	// Concurrent retries with one key create exactly one transaction.
	key2 := testkit.Key()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 100, Description: "Retry", IdempotencyKey: key2})
		}()
	}
	wg.Wait()
	if b := e.Balances(fam, child.UserID); b.Pocket != 600 {
		t.Fatalf("concurrent idempotency violated: %d", b.Pocket)
	}
	e.Verify()
}

// Concurrent purchases by two parents and the child must never overdraw.
func TestConcurrentSpendingNeverOverdraws(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	parent2 := e.AddParent(&fam, "Zweiter", child.UserID)
	if _, err := s.spending.OpeningBalance(ctx, fam.Parent, spending.Entry{Child: child.UserID, Amount: 1000, Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.cash.Payout(ctx, fam.Parent, cash.Entry{Child: child.UserID, Amount: 500, Description: "Bar", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	okPocket, okCash := 0, 0
	for i := 0; i < 30; i++ {
		wg.Add(3)
		for _, p := range []authz.Principal{fam.Parent, parent2} {
			go func(p authz.Principal) {
				defer wg.Done()
				if _, err := s.spending.Purchase(ctx, p, spending.Entry{Child: child.UserID, Amount: 70, Description: "Kauf", IdempotencyKey: testkit.Key()}); err == nil {
					mu.Lock()
					okPocket++
					mu.Unlock()
				} else if !errors.Is(err, ledger.ErrInsufficientFunds) {
					t.Error(err)
				}
			}(p)
		}
		go func() {
			defer wg.Done()
			if _, err := s.cash.Expense(ctx, child, cash.Entry{Child: child.UserID, Amount: 30, Description: "Bar", IdempotencyKey: testkit.Key()}); err == nil {
				mu.Lock()
				okCash++
				mu.Unlock()
			} else if !errors.Is(err, ledger.ErrInsufficientFunds) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	b := e.Balances(fam, child.UserID)
	if okPocket != 7 || b.Pocket != 500-7*70 {
		t.Fatalf("pocket purchases ok=%d balance=%d", okPocket, b.Pocket)
	}
	if okCash != 16 || b.Cash != 500-16*30 {
		t.Fatalf("cash expenses ok=%d balance=%d", okCash, b.Cash)
	}
	e.Verify()
}

func TestLedgerImmutableAndBalanced(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	tx, err := s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 500, Description: "x", IdempotencyKey: testkit.Key()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(ctx, `UPDATE ledger_transactions SET amount = 1 WHERE id = $1`, tx.ID); err == nil {
		t.Fatal("update of ledger transaction must fail")
	}
	if _, err := e.Pool.Exec(ctx, `DELETE FROM ledger_postings WHERE transaction_id = $1`, tx.ID); err == nil {
		t.Fatal("delete of ledger posting must fail")
	}
	if _, err := e.Pool.Exec(ctx, `UPDATE accounts SET balance = 99999 WHERE child_id = $1`, child.UserID); err == nil {
		t.Fatal("direct balance update must fail")
	}
	// An unbalanced transaction is rejected at commit.
	err = db.InTx(ctx, e.Pool, func(q pgx.Tx) error {
		acc, _ := ledger.ChildAccount(ctx, q, fam.ID, child.UserID, ledger.Pocket)
		ext, _ := ledger.SystemAccount(ctx, q, fam.ID, ledger.External)
		id := testkit.Key()
		_ = id
		txID := tx.ID // reuse shape
		_ = txID
		newID := mustUUID()
		if _, err := q.Exec(ctx, `INSERT INTO ledger_transactions (id, family_id, child_id, type, classification, currency, amount, effective_date, origin, description, source_account_id, dest_account_id, idempotency_key)
			VALUES ($1,$2,$3,'deposit','income','CHF',100,current_date,'system','x',$4,$5,$6)`, newID, fam.ID, child.UserID, ext, acc, testkit.Key()); err != nil {
			return err
		}
		_, err := q.Exec(ctx, `INSERT INTO ledger_postings (transaction_id, family_id, account_id, amount, currency) VALUES ($1,$2,$3,100,'CHF')`, newID, fam.ID, acc)
		return err
	})
	if err == nil {
		t.Fatal("unbalanced transaction must be rejected")
	}
	e.Verify()
}

func TestReversalRefundCorrection(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	p := fam.Parent
	if _, err := s.spending.Credit(ctx, p, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 5000, Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	buy, err := s.spending.Purchase(ctx, p, spending.Entry{Child: child.UserID, Amount: 2500, Description: "Spiel", IdempotencyKey: testkit.Key()})
	if err != nil {
		t.Fatal(err)
	}
	// Partial refunds up to the original amount.
	if _, err := s.spending.Refund(ctx, p, buy.ID, 1000, "Teilrückerstattung", testkit.Key()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.spending.Refund(ctx, p, buy.ID, 1600, "zu viel", testkit.Key()); !errors.Is(err, ledger.ErrRefundExceeds) {
		t.Fatalf("want refund exceeds, got %v", err)
	}
	if _, err := s.spending.Refund(ctx, p, buy.ID, 1500, "Rest", testkit.Key()); err != nil {
		t.Fatal(err)
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 5000 {
		t.Fatalf("after refunds pocket=%d", b.Pocket)
	}
	// An expense with refunds cannot be reversed (would double count).
	if _, err := s.spending.Reverse(ctx, p, buy.ID, "falsch", testkit.Key()); !errors.Is(err, ledger.ErrNotReversible) {
		t.Fatalf("want not reversible, got %v", err)
	}
	// Reversal + duplicate reversal.
	buy2, err := s.spending.Purchase(ctx, p, spending.Entry{Child: child.UserID, Amount: 700, Description: "Comic", IdempotencyKey: testkit.Key()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.spending.Reverse(ctx, p, buy2.ID, "Fehler", testkit.Key()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.spending.Reverse(ctx, p, buy2.ID, "nochmals", testkit.Key()); !errors.Is(err, ledger.ErrAlreadyReversed) {
		t.Fatalf("want already reversed, got %v", err)
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 5000 {
		t.Fatalf("after reversal pocket=%d", b.Pocket)
	}
	// Correction: reverse + corrected replacement.
	buy3, _ := s.spending.Purchase(ctx, p, spending.Entry{Child: child.UserID, Amount: 900, Description: "Kino", IdempotencyKey: testkit.Key()})
	if _, err := s.spending.Correct(ctx, p, buy3.ID, spending.Correction{Amount: 1200, Description: "Kino + Popcorn", Reason: "Betrag korrigiert"}, testkit.Key()); err != nil {
		t.Fatal(err)
	}
	if b := e.Balances(fam, child.UserID); b.Pocket != 3800 {
		t.Fatalf("after correction pocket=%d", b.Pocket)
	}
	// A reversal that would make an account negative is rejected.
	dep, _ := s.spending.Credit(ctx, p, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 1000, Description: "x", IdempotencyKey: testkit.Key()})
	if _, err := s.cash.Payout(ctx, p, cash.Entry{Child: child.UserID, Amount: 4800, Description: "alles bar", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.spending.Reverse(ctx, p, dep.ID, "x", testkit.Key()); !errors.Is(err, ledger.ErrInsufficientFunds) {
		t.Fatalf("want insufficient funds, got %v", err)
	}
	// Children cannot reverse.
	if _, err := s.spending.Reverse(ctx, child, dep.ID, "x", testkit.Key()); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("child reversal: %v", err)
	}
	e.Verify()
}

func TestCashReconciliation(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	if _, err := s.cash.Income(ctx, child, cash.Entry{Child: child.UserID, Amount: 5000, Description: "Geburtstag Grosi", IdempotencyKey: testkit.Key()}, true); err != nil {
		t.Fatal(err)
	}
	r, err := s.cash.Compare(ctx, child, child.UserID, 4750)
	if err != nil || r.Difference() != -250 {
		t.Fatalf("%v %v", r, err)
	}
	if _, err := s.cash.Reconcile(ctx, child, child.UserID, 5000, 4750, "", testkit.Key()); !errors.Is(err, cash.ErrReasonRequired) {
		t.Fatal("reason must be required")
	}
	if _, err := s.cash.Reconcile(ctx, child, child.UserID, 4000, 4750, "verloren", testkit.Key()); !errors.Is(err, cash.ErrBalanceChanged) {
		t.Fatal("stale expected balance must be rejected")
	}
	tx, err := s.cash.Reconcile(ctx, child, child.UserID, 5000, 4750, "Münz verloren", testkit.Key())
	if err != nil {
		t.Fatal(err)
	}
	if tx.Class != ledger.AdjustmentCl {
		t.Fatalf("class %s", tx.Class)
	}
	if b := e.Balances(fam, child.UserID); b.Cash != 4750 {
		t.Fatalf("cash %d", b.Cash)
	}
	e.Verify()
}

func TestSavingsGoalLifecycle(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Tim")
	if _, err := s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 20000, Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	g1, _ := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Velo", Target: 10000})
	g2, _ := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Spiel", Target: 5000})
	if _, err := s.savings.Contribute(ctx, child, g1, 10000, testkit.Key()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.savings.Contribute(ctx, child, g2, 3000, testkit.Key()); err != nil {
		t.Fatal(err)
	}
	goal, _ := s.savings.Get(ctx, child, g1)
	if goal.State != savings.Achieved {
		t.Fatalf("state %s", goal.State)
	}
	b := e.Balances(fam, child.UserID)
	if b.Total() != 20000 || b.Savings != 13000 || b.Free() != 7000 {
		t.Fatalf("%+v", b)
	}
	// Archiving with balance requires explicit release.
	if err := s.savings.Close(ctx, child, g2, savings.Archived, false, testkit.Key()); !errors.Is(err, savings.ErrHasBalance) {
		t.Fatalf("got %v", err)
	}
	if err := s.savings.Close(ctx, child, g2, savings.Archived, true, testkit.Key()); err != nil {
		t.Fatal(err)
	}
	if b := e.Balances(fam, child.UserID); b.Total() != 20000 || b.Savings != 10000 {
		t.Fatalf("money lost on archive: %+v", b)
	}
	// Goal purchase empties the pot and closes the goal.
	if _, err := s.spending.Purchase(ctx, fam.Parent, spending.Entry{Child: child.UserID, Amount: 10000, Description: "Velo", FundingGoal: g1, IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	if b := e.Balances(fam, child.UserID); b.Total() != 10000 || b.Savings != 0 {
		t.Fatalf("%+v", b)
	}
	// Sibling cannot touch goals.
	sib := e.Child(&fam, "Mia")
	if _, err := s.savings.Contribute(ctx, sib, g1, 1, testkit.Key()); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("sibling access: %v", err)
	}
	e.Verify()
}

func mustUUID() any { return idsNew() }
