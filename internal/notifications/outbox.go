// Package notifications implements the durable outbox, the in-app notification
// inbox and optional Web Push delivery.
//
// Business operations enqueue events in the same database transaction as the
// financial change. A background worker turns events into inbox notifications
// and push messages; delivery failures never roll back financial transactions.
package notifications

import (
	"context"
	"encoding/json"

	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Event kinds. The kind is also the translation key suffix "notification.<kind>".
const (
	RequestCreated    = "request_created"
	RequestApproved   = "request_approved"
	RequestRejected   = "request_rejected"
	RequestExecuted   = "request_executed"
	RequestExpired    = "request_expired"
	PurchaseRecorded  = "purchase_recorded"
	PayoutRecorded    = "payout_recorded"
	AllowanceCredited = "allowance_credited"
	GoalReached       = "goal_reached"
	CashRecordedChild = "cash_recorded_by_child"
	AllowanceFailed   = "allowance_failed"
)

// Event is a domain event to be delivered to family members.
type Event struct {
	Kind     string   `json:"kind"`
	FamilyID ids.UUID `json:"-"`
	ChildID  string   `json:"child_id"`
	// Audience: "parents" (assigned parents of the child), "child", or "both".
	Audience string         `json:"audience"`
	Params   map[string]any `json:"params"`
	Link     string         `json:"link"`
	// ExcludeUser suppresses the notification for the actor who caused it.
	ExcludeUser string `json:"exclude_user,omitempty"`
}

// Enqueue stores the event in the outbox using q (the caller's transaction).
func Enqueue(ctx context.Context, q db.Querier, e Event) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO outbox_events (id, family_id, kind, payload) VALUES ($1, $2, $3, $4)`,
		ids.New(), e.FamilyID, e.Kind, b)
	return err
}
