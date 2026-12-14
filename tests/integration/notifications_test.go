package integration

import (
	"context"
	"testing"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/testkit"
)

// TestNotificationRecipients checks that outbox events reach exactly the
// assigned parents of the child — never unassigned parents, the actor or
// members of another family.
func TestNotificationRecipients(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	fam := w.Family("N")
	child := w.Child(&fam, "Kai")
	assigned := w.AddParent(&fam, "Assigned", child.UserID)
	unassigned := w.AddParent(&fam, "Unassigned")
	other := w.Family("O")
	otherChild := w.Child(&other, "Zoe")

	if _, err := w.svc.Spending.Credit(ctx, w.Principal(fam.Parent.UserID), ledger.Deposit, spending.Entry{Child: child.UserID, Amount: testkit.CHF(10), Description: "Start", IdempotencyKey: testkit.Key()}); err != nil {
		t.Fatal(err)
	}
	reqID, err := w.svc.Requests.Create(ctx, child, requests.Input{Child: child.UserID, Kind: requests.CashPayout, Amount: testkit.CHF(3), Description: "Kino"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Notifications.ProcessOutbox(ctx, 100); err != nil {
		t.Fatal(err)
	}
	count := func(p authz.Principal) int {
		t.Helper()
		n, err := w.svc.Notifications.List(ctx, p, 50)
		if err != nil {
			t.Fatal(err)
		}
		return len(n)
	}
	for _, tc := range []struct {
		name string
		p    authz.Principal
		want int
	}{
		{"first parent (assigned)", w.Principal(fam.Parent.UserID), 1},
		{"second assigned parent", assigned, 1},
		{"unassigned parent", unassigned, 0},
		{"child (deposit only, not their own request)", child, 1},
		{"other family parent", other.Parent, 0},
		{"other family child", otherChild, 0},
	} {
		if got := count(tc.p); got != tc.want {
			t.Errorf("%s: %d notifications, want %d", tc.name, got, tc.want)
		}
	}
	// Processing again does not duplicate notifications.
	if _, err := w.svc.Notifications.ProcessOutbox(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if got := count(assigned); got != 1 {
		t.Fatalf("outbox reprocessing duplicated notifications: %d", got)
	}
	// The decision is delivered to the child, not to the deciding parent.
	if err := w.svc.Requests.Approve(ctx, assigned, reqID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Notifications.ProcessOutbox(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if got := count(child); got != 2 {
		t.Fatalf("child notifications after approval: %d, want deposit + approval", got)
	}
	if got := count(assigned); got != 1 {
		t.Fatalf("deciding parent was notified about their own decision: %d", got)
	}
	if got := count(otherChild); got != 0 {
		t.Fatal("other family received a notification")
	}
}
