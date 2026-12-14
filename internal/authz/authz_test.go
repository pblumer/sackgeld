package authz

import (
	"testing"

	"github.com/pblumer/sackgeld/internal/platform/ids"
)

func TestPolicies(t *testing.T) {
	childA, childB := ids.New(), ids.New()
	parent := Principal{UserID: ids.New(), FamilyID: ids.New(), Role: Parent, Children: []ids.UUID{childA}}
	child := Principal{UserID: childA, FamilyID: parent.FamilyID, Role: Child, Children: []ids.UUID{childA}}

	cases := []struct {
		name   string
		p      Principal
		action Action
		target ids.UUID
		want   bool
	}{
		{"parent views assigned child", parent, ViewChild, childA, true},
		{"parent cannot view unassigned child", parent, ViewChild, childB, false},
		{"parent records purchase", parent, RecordPurchase, childA, true},
		{"parent decides request", parent, DecideRequest, childA, true},
		{"parent cannot create request as child", parent, CreateRequest, childA, false},
		{"child views self", child, ViewChild, childA, true},
		{"child cannot view sibling", child, ViewChild, childB, false},
		{"child records own cash", child, RecordCashOwn, childA, true},
		{"child cannot credit pocket", child, CreditPocket, childA, false},
		{"child cannot record parent purchase", child, RecordPurchase, childA, false},
		{"child cannot decide own request", child, DecideRequest, childA, false},
		{"child cannot payout", child, CashPayout, childA, false},
		{"child cannot manage allowance", child, ManageAllowance, childA, false},
		{"child cannot correct transactions", child, CorrectTransactions, childA, false},
		{"child cannot manage devices", child, ManageDevices, childA, false},
		{"child creates request", child, CreateRequest, childA, true},
		{"zero principal denied", Principal{}, ViewChild, childA, false},
		{"invalid child denied", parent, ViewChild, ids.UUID{}, false},
	}
	for _, c := range cases {
		if got := c.p.Can(c.action, c.target); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	if parent.RequireParentOf(childA) != nil || child.RequireParentOf(childA) == nil {
		t.Fatal("RequireParentOf")
	}
	if child.RequireSelfChild(childA) != nil || parent.RequireSelfChild(childA) == nil {
		t.Fatal("RequireSelfChild")
	}
}
