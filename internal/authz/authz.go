// Package authz contains the authorization model: who may do what for which child.
//
// Every protected operation is authorized server-side against a Principal that is
// loaded from the database for each request, so revocations take effect immediately.
package authz

import (
	"errors"

	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Role of a family member.
type Role string

const (
	// Parent is a parent or authorized caregiver.
	Parent Role = "parent"
	// Child is a child with their own financial profile.
	Child Role = "child"
)

// ErrForbidden is returned when the principal lacks permission. Callers must not
// reveal whether the target exists.
var ErrForbidden = errors.New("forbidden")

// Principal is an authenticated family member.
type Principal struct {
	UserID      ids.UUID
	FamilyID    ids.UUID
	Role        Role
	DisplayName string
	Locale      string
	Theme       string
	// Children lists the children the principal may access: assigned children for
	// parents, the child itself for children.
	Children  []ids.UUID
	SessionID ids.UUID
	DeviceID  ids.UUID
}

// IsParent reports whether the principal is a parent.
func (p Principal) IsParent() bool { return p.Role == Parent && p.UserID.Valid }

// IsChild reports whether the principal is a child.
func (p Principal) IsChild() bool { return p.Role == Child && p.UserID.Valid }

// CanAccessChild reports whether the principal may view the child's data.
func (p Principal) CanAccessChild(child ids.UUID) bool {
	if !child.Valid || !p.UserID.Valid {
		return false
	}
	for _, c := range p.Children {
		if c == child {
			return true
		}
	}
	return false
}

// RequireChildAccess allows the child itself and assigned parents.
func (p Principal) RequireChildAccess(child ids.UUID) error {
	if p.CanAccessChild(child) {
		return nil
	}
	return ErrForbidden
}

// RequireParentOf allows only parents assigned to the child.
func (p Principal) RequireParentOf(child ids.UUID) error {
	if p.IsParent() && p.CanAccessChild(child) {
		return nil
	}
	return ErrForbidden
}

// RequireSelfChild allows only the child itself.
func (p Principal) RequireSelfChild(child ids.UUID) error {
	if p.IsChild() && p.UserID == child {
		return nil
	}
	return ErrForbidden
}

// RequireParent allows any active parent of the family.
func (p Principal) RequireParent() error {
	if p.IsParent() {
		return nil
	}
	return ErrForbidden
}

// Action names a permission decision used by the policy table.
type Action string

// Actions on child-scoped resources.
const (
	ViewChild           Action = "view_child"
	RecordCashOwn       Action = "record_cash_own"    // child records own cash expense/income, reconciliation
	ManageSavingsOwn    Action = "manage_savings_own" // goals, contributions, wishes
	CreateRequest       Action = "create_request"     // child requests payout/purchase
	CancelOwnRequest    Action = "cancel_own_request" // child cancels own request
	CreditPocket        Action = "credit_pocket"      // deposits, gifts, rewards into pocket
	RecordPurchase      Action = "record_purchase"    // parent-managed purchase
	CashPayout          Action = "cash_payout"        // parent hands out cash
	DecideRequest       Action = "decide_request"     // approve/reject/execute
	ManageAllowance     Action = "manage_allowance"   // recurring pocket money rules
	CorrectTransactions Action = "correct_transactions"
	ManageDevices       Action = "manage_devices"
	ExportData          Action = "export_data"
)

var parentActions = map[Action]bool{
	ViewChild: true, RecordCashOwn: true, ManageSavingsOwn: true, CancelOwnRequest: true,
	CreditPocket: true, RecordPurchase: true, CashPayout: true, DecideRequest: true,
	ManageAllowance: true, CorrectTransactions: true, ManageDevices: true, ExportData: true,
}

var childActions = map[Action]bool{
	ViewChild: true, RecordCashOwn: true, ManageSavingsOwn: true, CreateRequest: true,
	CancelOwnRequest: true, ExportData: true,
}

// Can reports whether the principal may perform action for child.
func (p Principal) Can(action Action, child ids.UUID) bool {
	if !p.CanAccessChild(child) {
		return false
	}
	switch p.Role {
	case Parent:
		return parentActions[action]
	case Child:
		return p.UserID == child && childActions[action]
	}
	return false
}

// Require returns ErrForbidden unless Can(action, child).
func (p Principal) Require(action Action, child ids.UUID) error {
	if p.Can(action, child) {
		return nil
	}
	return ErrForbidden
}
