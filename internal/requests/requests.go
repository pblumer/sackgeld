// Package requests implements child payout and purchase requests with parental
// approval, reservations and atomic execution.
//
// Lifecycle: pending -> approved -> executed, with rejected, cancelled and expired
// as terminal alternatives. A pending request does not touch money; approval
// reserves funds; only execution creates the ledger transaction.
package requests

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/savings"
)

// Kind of request.
type Kind string

const (
	CashPayout   Kind = "cash_payout"
	Purchase     Kind = "purchase"
	GoalPurchase Kind = "goal_purchase"
)

// Status of a request.
type Status string

const (
	Pending   Status = "pending"
	Approved  Status = "approved"
	Rejected  Status = "rejected"
	Cancelled Status = "cancelled"
	Executed  Status = "executed"
	Expired   Status = "expired"
)

// transitions lists the permitted status changes.
var transitions = map[Status][]Status{
	Pending:  {Approved, Rejected, Cancelled, Expired},
	Approved: {Executed, Rejected, Cancelled, Expired, Approved},
}

// CanTransition reports whether from -> to is permitted.
func CanTransition(from, to Status) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Open reports whether the status still allows changes.
func (s Status) Open() bool { return s == Pending || s == Approved }

// Errors.
var (
	ErrInvalidTransition = errors.New("request cannot change to this status")
	ErrAmountMismatch    = errors.New("amount differs from the approved amount; revise the approval first")
	ErrInvalid           = errors.New("invalid request")
)

// Lifetime of open requests before they expire.
const Lifetime = 14 * 24 * time.Hour

// Request is a payment request.
type Request struct {
	ID             ids.UUID
	ChildID        ids.UUID
	ChildName      string
	Kind           Kind
	Amount         money.Amount
	Description    string
	Notes          string
	CategoryID     ids.UUID
	SavingsGoalID  ids.UUID
	GoalName       string
	FundingAccount ids.UUID
	Status         Status
	DecidedBy      ids.UUID
	DecidedByName  string
	DecidedAt      *time.Time
	DecisionNote   string
	ExecutedByName string
	ExecutedAt     *time.Time
	TransactionID  ids.UUID
	ExpiresAt      time.Time
	CreatedAt      time.Time
}

// Service manages requests.
type Service struct {
	Pool    *pgxpool.Pool
	Ledger  *ledger.Service
	Savings *savings.Service
	Clock   clock.Clock
}

// Input creates a request.
type Input struct {
	Child       ids.UUID
	Kind        Kind
	Amount      money.Amount
	Description string
	Notes       string
	CategoryID  ids.UUID
	GoalID      ids.UUID
}

const reqSelect = `SELECT r.id, r.child_id, c.display_name, r.kind, r.amount, r.description, r.notes, r.category_id, r.savings_goal_id,
	coalesce(g.name, ''), r.funding_account_id, r.status, r.decided_by, coalesce(d.display_name, ''), r.decided_at, r.decision_note,
	coalesce(x.display_name, ''), r.executed_at, r.transaction_id, r.expires_at, r.created_at
	FROM payment_requests r JOIN users c ON c.id = r.child_id
	LEFT JOIN savings_goals g ON g.id = r.savings_goal_id
	LEFT JOIN users d ON d.id = r.decided_by
	LEFT JOIN users x ON x.id = r.executed_by`

func scan(row pgx.Row) (Request, error) {
	var r Request
	var kind, status string
	err := row.Scan(&r.ID, &r.ChildID, &r.ChildName, &kind, &r.Amount, &r.Description, &r.Notes, &r.CategoryID, &r.SavingsGoalID,
		&r.GoalName, &r.FundingAccount, &status, &r.DecidedBy, &r.DecidedByName, &r.DecidedAt, &r.DecisionNote,
		&r.ExecutedByName, &r.ExecutedAt, &r.TransactionID, &r.ExpiresAt, &r.CreatedAt)
	r.Kind, r.Status = Kind(kind), Status(status)
	return r, db.NotFound(err)
}

func record(ctx context.Context, q db.Querier, p authz.Principal, action string, r Request, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["amount"] = int64(r.Amount)
	return audit.Record(ctx, q, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
		Action: "request." + action, TargetType: "payment_request", TargetID: ids.String(r.ID), Details: details})
}

func event(ctx context.Context, q db.Querier, p authz.Principal, kind, audience string, r Request) error {
	return notifications.Enqueue(ctx, q, notifications.Event{Kind: kind, FamilyID: p.FamilyID, ChildID: ids.String(r.ChildID),
		Audience: audience, ExcludeUser: ids.String(p.UserID), Link: "/requests/" + ids.String(r.ID),
		Params: map[string]any{"amount": int64(r.Amount), "description": r.Description, "actor": p.DisplayName, "child": r.ChildName}})
}

// Create submits a request (children only, for themselves). No money moves.
func (s *Service) Create(ctx context.Context, p authz.Principal, in Input) (ids.UUID, error) {
	if err := p.Require(authz.CreateRequest, in.Child); err != nil {
		return ids.UUID{}, err
	}
	in.Description = strings.TrimSpace(in.Description)
	if in.Description == "" || utf8.RuneCountInString(in.Description) > 120 || utf8.RuneCountInString(in.Notes) > 500 {
		return ids.UUID{}, ErrInvalid
	}
	if err := money.ValidateTransaction(in.Amount); err != nil {
		return ids.UUID{}, err
	}
	id := ids.New()
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var funding ids.UUID
		var err error
		switch in.Kind {
		case CashPayout, Purchase:
			in.GoalID = ids.UUID{}
			funding, err = ledger.ChildAccount(ctx, tx, p.FamilyID, in.Child, ledger.Pocket)
		case GoalPurchase:
			var state string
			err = tx.QueryRow(ctx, `SELECT a.id, g.state FROM savings_goals g JOIN accounts a ON a.savings_goal_id = g.id
				WHERE g.family_id = $1 AND g.child_id = $2 AND g.id = $3`, p.FamilyID, in.Child, in.GoalID).Scan(&funding, &state)
			if err == nil && (state == savings.Purchased || state == savings.Archived) {
				err = savings.ErrClosed
			}
		default:
			return ErrInvalid
		}
		if err != nil {
			return db.NotFound(err)
		}
		if in.Kind == CashPayout {
			in.CategoryID = ids.UUID{}
		} else if err := categories.Validate(ctx, tx, p.FamilyID, in.CategoryID); err != nil {
			return err
		}
		now := s.Clock.Now()
		if _, err := tx.Exec(ctx, `INSERT INTO payment_requests (id, family_id, child_id, kind, amount, description, notes, category_id,
			savings_goal_id, funding_account_id, expires_at, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)`,
			id, p.FamilyID, in.Child, string(in.Kind), int64(in.Amount), in.Description, strings.TrimSpace(in.Notes), in.CategoryID,
			in.GoalID, funding, now.Add(Lifetime), now); err != nil {
			return err
		}
		r, err := scan(tx.QueryRow(ctx, reqSelect+` WHERE r.id = $1`, id))
		if err != nil {
			return err
		}
		if err := record(ctx, tx, p, "create", r, map[string]any{"kind": string(in.Kind)}); err != nil {
			return err
		}
		return event(ctx, tx, p, notifications.RequestCreated, "parents", r)
	})
	return id, err
}

// Get returns a request visible to the principal.
func (s *Service) Get(ctx context.Context, p authz.Principal, id ids.UUID) (Request, error) {
	r, err := scan(s.Pool.QueryRow(ctx, reqSelect+` WHERE r.family_id = $1 AND r.id = $2`, p.FamilyID, id))
	if err != nil {
		return r, err
	}
	if !p.CanAccessChild(r.ChildID) {
		return Request{}, db.ErrNotFound
	}
	return r, nil
}

// List returns requests of the given children (all accessible when child is invalid), newest first.
func (s *Service) List(ctx context.Context, p authz.Principal, child ids.UUID, openOnly bool, limit int) ([]Request, error) {
	children := p.Children
	if child.Valid {
		if err := p.RequireChildAccess(child); err != nil {
			return nil, err
		}
		children = []ids.UUID{child}
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, reqSelect+` WHERE r.family_id = $1 AND r.child_id = ANY($2) AND (NOT $3 OR r.status IN ('pending','approved'))
		ORDER BY (r.status IN ('pending','approved')) DESC, r.created_at DESC LIMIT $4`, p.FamilyID, children, openOnly, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PendingCount returns the number of requests awaiting a parent decision or execution.
func (s *Service) PendingCount(ctx context.Context, p authz.Principal) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM payment_requests WHERE family_id = $1 AND child_id = ANY($2) AND status IN ('pending','approved')`,
		p.FamilyID, p.Children).Scan(&n)
	return n, err
}

func (s *Service) lock(ctx context.Context, tx pgx.Tx, p authz.Principal, id ids.UUID) (Request, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM payment_requests WHERE family_id = $1 AND id = $2 FOR UPDATE`, p.FamilyID, id); err != nil {
		return Request{}, err
	}
	r, err := scan(tx.QueryRow(ctx, reqSelect+` WHERE r.family_id = $1 AND r.id = $2`, p.FamilyID, id))
	if err != nil {
		return r, err
	}
	if !p.CanAccessChild(r.ChildID) {
		return Request{}, db.ErrNotFound
	}
	return r, nil
}

func (s *Service) setStatus(ctx context.Context, tx pgx.Tx, r Request, to Status, set string, args ...any) error {
	if !CanTransition(r.Status, to) {
		return ErrInvalidTransition
	}
	q := `UPDATE payment_requests SET status = $2, updated_at = now()` + set + ` WHERE id = $1 AND status = $3`
	tag, err := tx.Exec(ctx, q, append([]any{r.ID, string(to), string(r.Status)}, args...)...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidTransition
	}
	return nil
}

func reserve(ctx context.Context, tx pgx.Tx, family ids.UUID, r Request, amount money.Amount) error {
	avail, _, err := ledger.LockForReservation(ctx, tx, family, r.FundingAccount)
	if err != nil {
		return err
	}
	if avail < amount {
		return ledger.ErrInsufficientFunds
	}
	_, err = tx.Exec(ctx, `INSERT INTO reservations (id, family_id, account_id, request_id, amount) VALUES ($1, $2, $3, $4, $5)`,
		ids.New(), family, r.FundingAccount, r.ID, int64(amount))
	return err
}

func release(ctx context.Context, tx pgx.Tx, request ids.UUID, status string) error {
	_, err := tx.Exec(ctx, `UPDATE reservations SET status = $2, closed_at = now() WHERE request_id = $1 AND status = 'active'`, request, status)
	return err
}

// Approve approves a pending request and reserves the funds (parents only).
func (s *Service) Approve(ctx context.Context, p authz.Principal, id ids.UUID, note string) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authz.DecideRequest, r.ChildID); err != nil {
			return err
		}
		if r.Status != Pending {
			return ErrInvalidTransition
		}
		if err := reserve(ctx, tx, p.FamilyID, r, r.Amount); err != nil {
			return err
		}
		if err := s.setStatus(ctx, tx, r, Approved, `, decided_by = $4, decided_at = now(), decision_note = $5, responsible_parent_id = $4, expires_at = $6`,
			p.UserID, clip(note), s.Clock.Now().Add(Lifetime)); err != nil {
			return err
		}
		if err := record(ctx, tx, p, "approve", r, nil); err != nil {
			return err
		}
		return event(ctx, tx, p, notifications.RequestApproved, "both", r)
	})
}

// Revise changes the amount of an approved request with an explicit new approval;
// the reservation is replaced atomically.
func (s *Service) Revise(ctx context.Context, p authz.Principal, id ids.UUID, amount money.Amount) error {
	if err := money.ValidateTransaction(amount); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authz.DecideRequest, r.ChildID); err != nil {
			return err
		}
		if r.Status != Approved {
			return ErrInvalidTransition
		}
		if _, err := tx.Exec(ctx, `DELETE FROM reservations WHERE request_id = $1 AND status = 'active'`, r.ID); err != nil {
			return err
		}
		if err := reserve(ctx, tx, p.FamilyID, r, amount); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE payment_requests SET amount = $2, decided_by = $3, decided_at = now(), updated_at = now() WHERE id = $1`,
			r.ID, int64(amount), p.UserID); err != nil {
			return err
		}
		return record(ctx, tx, p, "revise", r, map[string]any{"new_amount": int64(amount)})
	})
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 500 {
		s = string([]rune(s)[:500])
	}
	return s
}

// Reject rejects a pending or approved request and releases any reservation (parents only).
func (s *Service) Reject(ctx context.Context, p authz.Principal, id ids.UUID, note string) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authz.DecideRequest, r.ChildID); err != nil {
			return err
		}
		if err := s.setStatus(ctx, tx, r, Rejected, `, decided_by = $4, decided_at = now(), decision_note = $5`, p.UserID, clip(note)); err != nil {
			return err
		}
		if err := release(ctx, tx, r.ID, "released"); err != nil {
			return err
		}
		if err := record(ctx, tx, p, "reject", r, nil); err != nil {
			return err
		}
		return event(ctx, tx, p, notifications.RequestRejected, "both", r)
	})
}

// Cancel withdraws a request (the child itself or a parent) and releases any reservation.
func (s *Service) Cancel(ctx context.Context, p authz.Principal, id ids.UUID) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authz.CancelOwnRequest, r.ChildID); err != nil {
			return err
		}
		if err := s.setStatus(ctx, tx, r, Cancelled, ``); err != nil {
			return err
		}
		if err := release(ctx, tx, r.ID, "released"); err != nil {
			return err
		}
		return record(ctx, tx, p, "cancel", r, nil)
	})
}

// Execute performs an approved request: validates the reservation, posts the ledger
// transaction, consumes the reservation, marks the request executed, and writes the
// audit record and notification — all in one database transaction (parents only).
// amount must equal the approved amount.
func (s *Service) Execute(ctx context.Context, p authz.Principal, id ids.UUID, amount money.Amount) (ledger.Transaction, error) {
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authz.DecideRequest, r.ChildID); err != nil {
			return err
		}
		if r.Status != Approved {
			return ErrInvalidTransition
		}
		if amount != r.Amount {
			return ErrAmountMismatch
		}
		var resID ids.UUID
		var resAmount money.Amount
		if err := tx.QueryRow(ctx, `SELECT id, amount FROM reservations WHERE request_id = $1 AND status = 'active'`, r.ID).Scan(&resID, &resAmount); err != nil || resAmount != r.Amount {
			return ErrInvalidTransition
		}
		req := ledger.PostRequest{FamilyID: p.FamilyID, ChildID: r.ChildID, Amount: r.Amount, Actor: ledger.Actor{UserID: p.UserID},
			Description: r.Description, Notes: r.Notes, CategoryID: r.CategoryID, RequestID: r.ID, SavingsGoalID: r.SavingsGoalID,
			IdempotencyKey: "request:" + ids.String(r.ID), ConsumeReservation: resID, Source: r.FundingAccount}
		switch r.Kind {
		case CashPayout:
			req.Type = ledger.CashPayout
			req.Dest, err = ledger.ChildAccount(ctx, tx, p.FamilyID, r.ChildID, ledger.Cash)
		case Purchase:
			req.Type = ledger.Purchase
			req.Dest, err = ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.External)
		case GoalPurchase:
			req.Type = ledger.SavingsGoalPurchase
			req.Dest, err = ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.External)
		}
		if err != nil {
			return err
		}
		t, _, err := s.Ledger.Post(ctx, tx, req)
		if err != nil {
			return err
		}
		out = t
		if err := release(ctx, tx, r.ID, "consumed"); err != nil {
			return err
		}
		if err := s.setStatus(ctx, tx, r, Executed, `, executed_by = $4, executed_at = now(), transaction_id = $5`, p.UserID, t.ID); err != nil {
			return err
		}
		if r.Kind == GoalPurchase {
			if err := savings.MarkPurchasedIfEmpty(ctx, tx, r.SavingsGoalID); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, p, "execute", r, map[string]any{"transaction": ids.String(t.ID)}); err != nil {
			return err
		}
		return event(ctx, tx, p, notifications.RequestExecuted, "both", r)
	})
	return out, err
}

// ExpireDue expires open requests past their expiry and releases reservations.
// Runs in the background worker.
func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	n := 0
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, family_id, child_id, amount, description FROM payment_requests
			WHERE status IN ('pending','approved') AND expires_at <= $1 ORDER BY expires_at LIMIT 200 FOR UPDATE SKIP LOCKED`, s.Clock.Now())
		if err != nil {
			return err
		}
		type item struct {
			id, family, child ids.UUID
			amount            money.Amount
			desc              string
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.family, &it.child, &it.amount, &it.desc); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		for _, it := range items {
			if _, err := tx.Exec(ctx, `UPDATE payment_requests SET status = 'expired', updated_at = now() WHERE id = $1`, it.id); err != nil {
				return err
			}
			if err := release(ctx, tx, it.id, "released"); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Event{FamilyID: it.family, ActorRole: "system", Action: "request.expire",
				TargetType: "payment_request", TargetID: ids.String(it.id)}); err != nil {
				return err
			}
			if err := notifications.Enqueue(ctx, tx, notifications.Event{Kind: notifications.RequestExpired, FamilyID: it.family,
				ChildID: ids.String(it.child), Audience: "both", Link: "/requests/" + ids.String(it.id),
				Params: map[string]any{"amount": int64(it.amount), "description": it.desc}}); err != nil {
				return err
			}
		}
		n = len(items)
		return nil
	})
	return n, err
}
