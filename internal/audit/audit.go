// Package audit records security-relevant and financial actions.
package audit

import (
	"context"
	"encoding/json"

	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Outcome of an audited action.
type Outcome string

const (
	Success Outcome = "success"
	Denied  Outcome = "denied"
	Failure Outcome = "failure"
)

// Event describes one audited action. Details must never contain secrets.
type Event struct {
	FamilyID      ids.UUID
	ActorID       ids.UUID
	ActorRole     string
	Action        string
	TargetType    string
	TargetID      string
	Outcome       Outcome
	CorrelationID string
	Details       map[string]any
}

type ctxKey struct{}

// WithCorrelation stores a request correlation id in the context.
func WithCorrelation(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// Correlation returns the correlation id stored in ctx.
func Correlation(ctx context.Context) string {
	s, _ := ctx.Value(ctxKey{}).(string)
	return s
}

// Record writes an audit event using q (typically the surrounding transaction,
// so that financial actions and their audit records commit atomically).
func Record(ctx context.Context, q db.Querier, e Event) error {
	if e.Outcome == "" {
		e.Outcome = Success
	}
	if e.CorrelationID == "" {
		e.CorrelationID = Correlation(ctx)
	}
	details := []byte("{}")
	if len(e.Details) > 0 {
		b, err := json.Marshal(e.Details)
		if err != nil {
			return err
		}
		details = b
	}
	_, err := q.Exec(ctx, `INSERT INTO audit_events
		(family_id, actor_id, actor_role, action, target_type, target_id, outcome, correlation_id, details)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9)`,
		e.FamilyID, e.ActorID, e.ActorRole, e.Action, e.TargetType, e.TargetID, string(e.Outcome), e.CorrelationID, details)
	return err
}

// Entry is a stored audit event for display.
type Entry struct {
	ID         int64
	ActorID    ids.UUID
	ActorName  string
	Action     string
	TargetType string
	TargetID   string
	Outcome    string
	CreatedAt  any
}
