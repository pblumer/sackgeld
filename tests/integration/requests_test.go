package integration

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/testkit"
)

func requestSvc(e *testkit.Env, s services) *requests.Service {
	return &requests.Service{Pool: e.Pool, Ledger: s.ledger, Savings: s.savings, Clock: e.Clock}
}

func TestRequestLifecycleAndReservation(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	rq := requestSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	parent2 := e.AddParent(&fam, "Mama", child.UserID)
	if _, err := s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 3000, Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	id, err := rq.Create(ctx, child, requests.Input{Child: child.UserID, Kind: requests.CashPayout, Amount: 2000, Description: "Für Kino"})
	if err != nil {
		t.Fatal(err)
	}
	// Pending does not reduce balances.
	if b := e.Balances(fam, child.UserID); b.Free() != 3000 || b.Reserved() != 0 {
		t.Fatalf("%+v", b)
	}
	// Child cannot approve or execute own request.
	if err := rq.Approve(ctx, child, id, ""); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("child approve: %v", err)
	}
	// Two parents approve concurrently: exactly one succeeds.
	var ok int32
	var wg sync.WaitGroup
	for _, p := range []authz.Principal{fam.Parent, parent2, fam.Parent, parent2} {
		wg.Add(1)
		go func(p authz.Principal) {
			defer wg.Done()
			if err := rq.Approve(ctx, p, id, ""); err == nil {
				atomic.AddInt32(&ok, 1)
			}
		}(p)
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("approvals succeeded %d times", ok)
	}
	b := e.Balances(fam, child.UserID)
	if b.Reserved() != 2000 || b.Free() != 1000 || b.Total() != 3000 {
		t.Fatalf("after approval %+v", b)
	}
	// Reserved money cannot be spent by unrelated operations.
	if _, err := s.spending.Purchase(ctx, fam.Parent, spending.Entry{Child: child.UserID, Amount: 1500, Description: "x", IdempotencyKey: testkit.Key()}); !errors.Is(err, ledger.ErrFundsReserved) {
		t.Fatalf("want funds reserved, got %v", err)
	}
	if _, err := s.cash.Payout(ctx, fam.Parent, cash.Entry{Child: child.UserID, Amount: 1001, Description: "x", IdempotencyKey: testkit.Key()}); !errors.Is(err, ledger.ErrFundsReserved) {
		t.Fatalf("want funds reserved, got %v", err)
	}
	// Amount mismatch requires revision.
	if _, err := rq.Execute(ctx, fam.Parent, id, 2500); !errors.Is(err, requests.ErrAmountMismatch) {
		t.Fatalf("mismatch: %v", err)
	}
	// Concurrent execution by both parents: exactly one ledger transaction.
	ok = 0
	for _, p := range []authz.Principal{fam.Parent, parent2, fam.Parent, parent2} {
		wg.Add(1)
		go func(p authz.Principal) {
			defer wg.Done()
			if _, err := rq.Execute(ctx, p, id, 2000); err == nil {
				atomic.AddInt32(&ok, 1)
			}
		}(p)
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("executions succeeded %d times", ok)
	}
	b = e.Balances(fam, child.UserID)
	if b.Pocket != 1000 || b.Cash != 2000 || b.Reserved() != 0 || b.Total() != 3000 {
		t.Fatalf("after execution %+v", b)
	}
	r, _ := rq.Get(ctx, child, id)
	if r.Status != requests.Executed || !r.TransactionID.Valid {
		t.Fatalf("request %+v", r)
	}
	e.Verify()
}

func TestRequestRejectCancelExpireRevise(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	rq := requestSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	sib := e.Child(&fam, "Mia")
	if _, err := s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 5000, Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	a, _ := rq.Create(ctx, child, requests.Input{Child: child.UserID, Kind: requests.Purchase, Amount: 1000, Description: "Buch"})
	b, _ := rq.Create(ctx, child, requests.Input{Child: child.UserID, Kind: requests.Purchase, Amount: 1000, Description: "Spiel"})
	c, _ := rq.Create(ctx, child, requests.Input{Child: child.UserID, Kind: requests.CashPayout, Amount: 1000, Description: "Bar"})
	// Sibling can neither see nor cancel.
	if _, err := rq.Get(ctx, sib, a); err == nil {
		t.Fatal("sibling saw request")
	}
	if err := rq.Cancel(ctx, sib, a); err == nil {
		t.Fatal("sibling cancelled request")
	}
	// Child cannot create a request for a sibling.
	if _, err := rq.Create(ctx, child, requests.Input{Child: sib.UserID, Kind: requests.CashPayout, Amount: 100, Description: "x"}); !errors.Is(err, authz.ErrForbidden) {
		t.Fatal("cross-child request")
	}
	_ = rq.Approve(ctx, fam.Parent, a, "")
	if err := rq.Reject(ctx, fam.Parent, a, "nicht jetzt"); err != nil {
		t.Fatal(err)
	}
	if err := rq.Cancel(ctx, child, b); err != nil {
		t.Fatal(err)
	}
	if err := rq.Approve(ctx, fam.Parent, b, ""); !errors.Is(err, requests.ErrInvalidTransition) {
		t.Fatalf("approve cancelled: %v", err)
	}
	_ = rq.Approve(ctx, fam.Parent, c, "")
	if err := rq.Revise(ctx, fam.Parent, c, 1200); err != nil {
		t.Fatal(err)
	}
	if bal := e.Balances(fam, child.UserID); bal.Reserved() != 1200 {
		t.Fatalf("reserved %d", bal.Reserved())
	}
	e.Clock.Advance(15 * 24 * time.Hour)
	n, err := rq.ExpireDue(ctx)
	if err != nil || n != 1 {
		t.Fatalf("expired %d %v", n, err)
	}
	if bal := e.Balances(fam, child.UserID); bal.Reserved() != 0 || bal.Free() != 5000 {
		t.Fatalf("%+v", bal)
	}
	if _, err := rq.Execute(ctx, fam.Parent, c, 1200); !errors.Is(err, requests.ErrInvalidTransition) {
		t.Fatalf("execute expired: %v", err)
	}
	e.Verify()
}

func TestGoalPurchaseRequest(t *testing.T) {
	e := testkit.New(t)
	s := newServices(e)
	rq := requestSvc(e, s)
	ctx := context.Background()
	fam := e.Family("A")
	child := e.Child(&fam, "Lena")
	_, _ = s.spending.Credit(ctx, fam.Parent, ledger.Deposit, spending.Entry{Child: child.UserID, Amount: 12000, Description: "Start", IdempotencyKey: testkit.Key()})
	g, _ := s.savings.Create(ctx, child, child.UserID, savings.GoalInput{Name: "Headset", Target: 12000})
	if _, err := s.savings.Contribute(ctx, child, g, 12000, testkit.Key()); err != nil {
		t.Fatal(err)
	}
	id, err := rq.Create(ctx, child, requests.Input{Child: child.UserID, Kind: requests.GoalPurchase, Amount: 12000, Description: "Headset kaufen", GoalID: g})
	if err != nil {
		t.Fatal(err)
	}
	if err := rq.Approve(ctx, fam.Parent, id, ""); err != nil {
		t.Fatal(err)
	}
	// Child cannot withdraw reserved savings.
	if _, err := s.savings.Withdraw(ctx, child, g, 100, testkit.Key()); !errors.Is(err, ledger.ErrFundsReserved) {
		t.Fatalf("withdraw reserved: %v", err)
	}
	if _, err := rq.Execute(ctx, fam.Parent, id, 12000); err != nil {
		t.Fatal(err)
	}
	goal, _ := s.savings.Get(ctx, child, g)
	if goal.State != savings.Purchased || goal.Saved != 0 {
		t.Fatalf("goal %+v", goal)
	}
	if b := e.Balances(fam, child.UserID); b.Total() != 0 {
		t.Fatalf("%+v", b)
	}
	e.Verify()
}
