// Package cash implements the physical cash wallet: payouts, returns, cash
// expenses, cash income and the "Portemonnaie zählen" reconciliation.
package cash

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Errors.
var (
	ErrNoDifference   = errors.New("counted amount equals recorded balance")
	ErrReasonRequired = errors.New("a reason is required")
	ErrBalanceChanged = errors.New("cash balance changed in the meantime")
)

// Service records cash movements.
type Service struct {
	Pool   *pgxpool.Pool
	Ledger *ledger.Service
}

// Entry is the input for a cash movement.
type Entry struct {
	Child          ids.UUID
	Amount         money.Amount
	Description    string
	Notes          string
	CategoryID     ids.UUID
	Date           time.Time
	IdempotencyKey string
}

func actorOf(p authz.Principal) ledger.Actor {
	return ledger.Actor{UserID: p.UserID, Child: p.IsChild()}
}

func (s *Service) post(ctx context.Context, p authz.Principal, e Entry, typ ledger.Type, srcKind, dstKind ledger.AccountKind, notify *notifications.Event) (ledger.Transaction, error) {
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := categories.Validate(ctx, tx, p.FamilyID, e.CategoryID); err != nil {
			return err
		}
		src, err := account(ctx, tx, p.FamilyID, e.Child, srcKind)
		if err != nil {
			return err
		}
		dst, err := account(ctx, tx, p.FamilyID, e.Child, dstKind)
		if err != nil {
			return err
		}
		t, created, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{
			FamilyID: p.FamilyID, ChildID: e.Child, Type: typ, Amount: e.Amount, Source: src, Dest: dst,
			EffectiveDate: e.Date, Actor: actorOf(p), Description: e.Description, Notes: e.Notes,
			CategoryID: e.CategoryID, IdempotencyKey: e.IdempotencyKey,
		})
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		if err := audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "ledger." + string(typ), TargetType: "transaction", TargetID: ids.String(t.ID),
			Details: map[string]any{"amount": int64(t.Amount), "child": ids.String(e.Child)}}); err != nil {
			return err
		}
		if notify != nil {
			n := *notify
			n.FamilyID = p.FamilyID
			n.ChildID = ids.String(e.Child)
			n.ExcludeUser = ids.String(p.UserID)
			if n.Params == nil {
				n.Params = map[string]any{}
			}
			n.Params["amount"] = int64(t.Amount)
			n.Params["description"] = t.Description
			n.Params["actor"] = p.DisplayName
			n.Link = "/tx/" + ids.String(t.ID)
			return notifications.Enqueue(ctx, tx, n)
		}
		return nil
	})
	return out, err
}

func account(ctx context.Context, q db.Querier, family, child ids.UUID, kind ledger.AccountKind) (ids.UUID, error) {
	if kind.IsAsset() {
		return ledger.ChildAccount(ctx, q, family, child, kind)
	}
	return ledger.SystemAccount(ctx, q, family, kind)
}

// Payout records that a parent handed physical cash to the child. It transfers
// money from the pocket money account to the cash wallet; wealth is unchanged.
func (s *Service) Payout(ctx context.Context, p authz.Principal, e Entry) (ledger.Transaction, error) {
	if err := p.Require(authz.CashPayout, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	return s.post(ctx, p, e, ledger.CashPayout, ledger.Pocket, ledger.Cash,
		&notifications.Event{Kind: notifications.PayoutRecorded, Audience: "both"})
}

// Return records that the child returned physical cash to a parent.
func (s *Service) Return(ctx context.Context, p authz.Principal, e Entry) (ledger.Transaction, error) {
	if err := p.Require(authz.CashPayout, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	return s.post(ctx, p, e, ledger.CashReturn, ledger.Cash, ledger.Pocket, nil)
}

// Expense records a purchase paid with physical cash. Children may record their own.
func (s *Service) Expense(ctx context.Context, p authz.Principal, e Entry) (ledger.Transaction, error) {
	if err := p.Require(authz.RecordCashOwn, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	var n *notifications.Event
	if p.IsChild() {
		n = &notifications.Event{Kind: notifications.CashRecordedChild, Audience: "parents"}
	}
	return s.post(ctx, p, e, ledger.CashExpense, ledger.Cash, ledger.External, n)
}

// Income records cash received from outside (e.g. a birthday gift from grandparents).
func (s *Service) Income(ctx context.Context, p authz.Principal, e Entry, gift bool) (ledger.Transaction, error) {
	if err := p.Require(authz.RecordCashOwn, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	typ := ledger.CashIncome
	if gift {
		typ = ledger.Gift
	}
	var n *notifications.Event
	if p.IsChild() {
		n = &notifications.Event{Kind: notifications.CashRecordedChild, Audience: "parents"}
	}
	return s.post(ctx, p, e, typ, ledger.External, ledger.Cash, n)
}

// Reconciliation is the result of counting the wallet.
type Reconciliation struct {
	Recorded money.Amount
	Counted  money.Amount
}

// Difference is counted minus recorded.
func (r Reconciliation) Difference() money.Amount { return r.Counted - r.Recorded }

// Compare returns the recorded balance next to the counted amount without changing anything.
func (s *Service) Compare(ctx context.Context, p authz.Principal, child ids.UUID, counted money.Amount) (Reconciliation, error) {
	if err := p.Require(authz.RecordCashOwn, child); err != nil {
		return Reconciliation{}, err
	}
	b, err := ledger.ChildBalances(ctx, s.Pool, p.FamilyID, child)
	if err != nil {
		return Reconciliation{}, err
	}
	return Reconciliation{Recorded: b.Cash, Counted: counted}, nil
}

// Reconcile posts an explicitly confirmed cash adjustment so that the recorded cash
// balance matches the counted amount. expected must equal the recorded balance the
// user reviewed; otherwise ErrBalanceChanged is returned and nothing is posted.
func (s *Service) Reconcile(ctx context.Context, p authz.Principal, child ids.UUID, expected, counted money.Amount, reason, key string) (ledger.Transaction, error) {
	if err := p.Require(authz.RecordCashOwn, child); err != nil {
		return ledger.Transaction{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ledger.Transaction{}, ErrReasonRequired
	}
	if counted < 0 || counted > money.MaxTransaction {
		return ledger.Transaction{}, money.ErrOutOfRange
	}
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		cashAcc, err := ledger.ChildAccount(ctx, tx, p.FamilyID, child, ledger.Cash)
		if err != nil {
			return err
		}
		adj, err := ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.Adjustment)
		if err != nil {
			return err
		}
		var current money.Amount
		if err := tx.QueryRow(ctx, `SELECT balance FROM accounts WHERE id = $1 FOR UPDATE`, cashAcc).Scan(&current); err != nil {
			return err
		}
		if current != expected {
			// An idempotent retry after success sees the new balance; return the original result.
			var existing ids.UUID
			if err := tx.QueryRow(ctx, `SELECT id FROM ledger_transactions WHERE family_id = $1 AND idempotency_key = $2`, p.FamilyID, key).Scan(&existing); err == nil {
				out, err = s.Ledger.Get(ctx, tx, p.FamilyID, existing)
				return err
			}
			return ErrBalanceChanged
		}
		diff := counted - current
		if diff == 0 {
			return ErrNoDifference
		}
		req := ledger.PostRequest{FamilyID: p.FamilyID, ChildID: child, Type: ledger.CashAdjustment,
			Actor: actorOf(p), Description: reason, IdempotencyKey: key}
		if diff > 0 {
			req.Amount, req.Source, req.Dest = diff, adj, cashAcc
		} else {
			req.Amount, req.Source, req.Dest = -diff, cashAcc, adj
		}
		t, created, err := s.Ledger.Post(ctx, tx, req)
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		if err := audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "ledger.cash_adjustment", TargetType: "transaction", TargetID: ids.String(t.ID),
			Details: map[string]any{"recorded": int64(current), "counted": int64(counted)}}); err != nil {
			return err
		}
		if p.IsChild() {
			return notifications.Enqueue(ctx, tx, notifications.Event{Kind: notifications.CashRecordedChild, FamilyID: p.FamilyID,
				ChildID: ids.String(child), Audience: "parents", ExcludeUser: ids.String(p.UserID),
				Params: map[string]any{"amount": int64(t.Amount), "description": t.Description, "actor": p.DisplayName},
				Link:   "/tx/" + ids.String(t.ID)})
		}
		return nil
	})
	return out, err
}
