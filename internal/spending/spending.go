// Package spending implements parent-managed money movements: deposits, gifts,
// rewards, opening balances, purchases on behalf of the child, refunds and
// corrections (reversal and corrected replacement).
package spending

import (
	"context"
	"errors"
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
	ErrInvalidFunding = errors.New("invalid funding source")
	ErrNotCorrectable = errors.New("transaction type cannot be corrected")
)

// Service records parent-managed transactions.
type Service struct {
	Pool   *pgxpool.Pool
	Ledger *ledger.Service
}

// Entry is the input for a parent-managed transaction.
type Entry struct {
	Child       ids.UUID
	Amount      money.Amount
	Description string
	Notes       string
	CategoryID  ids.UUID
	Date        time.Time
	// FundingGoal: when valid, a purchase is paid from this savings goal's pot.
	FundingGoal ids.UUID
	// ToCash: credit the cash wallet instead of the pocket money account (gifts, rewards).
	ToCash         bool
	IdempotencyKey string
}

func audited(ctx context.Context, tx pgx.Tx, p authz.Principal, t ledger.Transaction, action string) error {
	return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
		Action: action, TargetType: "transaction", TargetID: ids.String(t.ID),
		Details: map[string]any{"amount": int64(t.Amount), "child": ids.String(t.ChildID), "type": string(t.Type)}})
}

func notify(ctx context.Context, tx pgx.Tx, p authz.Principal, t ledger.Transaction, kind, audience string) error {
	return notifications.Enqueue(ctx, tx, notifications.Event{Kind: kind, FamilyID: p.FamilyID, ChildID: ids.String(t.ChildID),
		Audience: audience, ExcludeUser: ids.String(p.UserID), Link: "/tx/" + ids.String(t.ID),
		Params: map[string]any{"amount": int64(t.Amount), "description": t.Description, "actor": p.DisplayName}})
}

// Credit records income into the child's pocket money account (or cash wallet for
// gifts and rewards): deposit, gift, reward or manual pocket money.
func (s *Service) Credit(ctx context.Context, p authz.Principal, typ ledger.Type, e Entry) (ledger.Transaction, error) {
	if err := p.Require(authz.CreditPocket, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	switch typ {
	case ledger.Deposit, ledger.Gift, ledger.Reward, ledger.ManualAllowance:
	default:
		return ledger.Transaction{}, ledger.ErrInvalidType
	}
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		ext, err := ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.External)
		if err != nil {
			return err
		}
		kind := ledger.Pocket
		if e.ToCash && (typ == ledger.Gift || typ == ledger.Reward) {
			kind = ledger.Cash
		}
		dst, err := ledger.ChildAccount(ctx, tx, p.FamilyID, e.Child, kind)
		if err != nil {
			return err
		}
		t, created, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: p.FamilyID, ChildID: e.Child, Type: typ,
			Amount: e.Amount, Source: ext, Dest: dst, EffectiveDate: e.Date, Actor: ledger.Actor{UserID: p.UserID},
			Description: e.Description, Notes: e.Notes, IdempotencyKey: e.IdempotencyKey})
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		if err := audited(ctx, tx, p, t, "ledger."+string(typ)); err != nil {
			return err
		}
		return notify(ctx, tx, p, t, notifications.AllowanceCredited, "child")
	})
	return out, err
}

// OpeningBalance records an initial balance of the pocket money account or cash wallet.
func (s *Service) OpeningBalance(ctx context.Context, p authz.Principal, e Entry) (ledger.Transaction, error) {
	if err := p.Require(authz.CreditPocket, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		adj, err := ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.Adjustment)
		if err != nil {
			return err
		}
		kind := ledger.Pocket
		if e.ToCash {
			kind = ledger.Cash
		}
		dst, err := ledger.ChildAccount(ctx, tx, p.FamilyID, e.Child, kind)
		if err != nil {
			return err
		}
		t, created, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: p.FamilyID, ChildID: e.Child, Type: ledger.OpeningBalance,
			Amount: e.Amount, Source: adj, Dest: dst, EffectiveDate: e.Date, Actor: ledger.Actor{UserID: p.UserID},
			Description: e.Description, Notes: e.Notes, IdempotencyKey: e.IdempotencyKey})
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		return audited(ctx, tx, p, t, "ledger.opening_balance")
	})
	return out, err
}

// Purchase records a purchase made by a parent on behalf of the child, paid from
// the pocket money account or, explicitly, from a savings goal's pot.
// Money reserved for approved requests is never used.
func (s *Service) Purchase(ctx context.Context, p authz.Principal, e Entry) (ledger.Transaction, error) {
	if err := p.Require(authz.RecordPurchase, e.Child); err != nil {
		return ledger.Transaction{}, err
	}
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := categories.Validate(ctx, tx, p.FamilyID, e.CategoryID); err != nil {
			return err
		}
		ext, err := ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.External)
		if err != nil {
			return err
		}
		typ := ledger.Purchase
		var src ids.UUID
		if e.FundingGoal.Valid {
			src, err = goalAccount(ctx, tx, p.FamilyID, e.Child, e.FundingGoal)
			typ = ledger.SavingsGoalPurchase
		} else {
			src, err = ledger.ChildAccount(ctx, tx, p.FamilyID, e.Child, ledger.Pocket)
		}
		if err != nil {
			return err
		}
		t, created, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: p.FamilyID, ChildID: e.Child, Type: typ,
			Amount: e.Amount, Source: src, Dest: ext, EffectiveDate: e.Date, Actor: ledger.Actor{UserID: p.UserID},
			Description: e.Description, Notes: e.Notes, CategoryID: e.CategoryID, SavingsGoalID: e.FundingGoal,
			IdempotencyKey: e.IdempotencyKey})
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		if err := audited(ctx, tx, p, t, "ledger."+string(typ)); err != nil {
			return err
		}
		return notify(ctx, tx, p, t, notifications.PurchaseRecorded, "both")
	})
	return out, err
}

func goalAccount(ctx context.Context, q db.Querier, family, child, goal ids.UUID) (ids.UUID, error) {
	var acc ids.UUID
	err := q.QueryRow(ctx, `SELECT a.id FROM accounts a JOIN savings_goals g ON g.id = a.savings_goal_id
		WHERE a.family_id = $1 AND g.child_id = $2 AND g.id = $3`, family, child, goal).Scan(&acc)
	if err != nil {
		return ids.UUID{}, ErrInvalidFunding
	}
	return acc, nil
}

// Get returns a transaction visible to the principal together with related
// corrections and the refundable amount.
func (s *Service) Get(ctx context.Context, p authz.Principal, id ids.UUID) (ledger.Transaction, []ledger.Transaction, money.Amount, error) {
	t, err := s.Ledger.Get(ctx, s.Pool, p.FamilyID, id)
	if err != nil {
		return t, nil, 0, err
	}
	if err := p.RequireChildAccess(t.ChildID); err != nil {
		return ledger.Transaction{}, nil, 0, db.ErrNotFound
	}
	rel, err := s.Ledger.Related(ctx, s.Pool, p.FamilyID, id)
	if err != nil {
		return t, nil, 0, err
	}
	left, err := s.Ledger.Refundable(ctx, s.Pool, p.FamilyID, id)
	return t, rel, left, err
}

// CanRefund reports whether the principal may refund t: parents always, children
// only cash expenses they entered themselves.
func CanRefund(p authz.Principal, t ledger.Transaction) bool {
	if p.Can(authz.CorrectTransactions, t.ChildID) {
		return true
	}
	return p.IsChild() && p.UserID == t.ChildID && t.Type == ledger.CashExpense && t.EnteredByChild
}

// Refund records a full or partial refund linked to an original expense.
func (s *Service) Refund(ctx context.Context, p authz.Principal, original ids.UUID, amount money.Amount, desc, key string) (ledger.Transaction, error) {
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		orig, err := s.Ledger.Get(ctx, tx, p.FamilyID, original)
		if err != nil {
			return err
		}
		if !p.CanAccessChild(orig.ChildID) {
			return db.ErrNotFound
		}
		if !CanRefund(p, orig) {
			return authz.ErrForbidden
		}
		ext, err := ledger.SystemAccount(ctx, tx, p.FamilyID, ledger.External)
		if err != nil {
			return err
		}
		// Refunds of closed savings goals go to the pocket money account.
		var dest ids.UUID
		if orig.SourceKind == ledger.Savings {
			var state string
			if err := tx.QueryRow(ctx, `SELECT state FROM savings_goals WHERE id = $1`, orig.SavingsGoalID).Scan(&state); err == nil &&
				(state == "purchased" || state == "archived") {
				if dest, err = ledger.ChildAccount(ctx, tx, p.FamilyID, orig.ChildID, ledger.Pocket); err != nil {
					return err
				}
			}
		}
		t, created, err := s.Ledger.Refund(ctx, tx, p.FamilyID, original, amount, ext, dest,
			ledger.Actor{UserID: p.UserID, Child: p.IsChild()}, desc, key)
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		return audited(ctx, tx, p, t, "ledger.refund")
	})
	return out, err
}

// Reverse fully reverses a transaction with a compensating transaction (parents only).
func (s *Service) Reverse(ctx context.Context, p authz.Principal, original ids.UUID, reason, key string) (ledger.Transaction, error) {
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		orig, err := s.Ledger.Get(ctx, tx, p.FamilyID, original)
		if err != nil {
			return err
		}
		if !p.CanAccessChild(orig.ChildID) {
			return db.ErrNotFound
		}
		if err := p.Require(authz.CorrectTransactions, orig.ChildID); err != nil {
			return err
		}
		t, created, err := s.Ledger.Reverse(ctx, tx, p.FamilyID, original, ledger.Actor{UserID: p.UserID}, reason, key)
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		return audited(ctx, tx, p, t, "ledger.reversal")
	})
	return out, err
}

var correctable = map[ledger.Type]bool{
	ledger.Deposit: true, ledger.Gift: true, ledger.Reward: true, ledger.ManualAllowance: true,
	ledger.CashPayout: true, ledger.CashReturn: true, ledger.CashExpense: true, ledger.CashIncome: true,
	ledger.Purchase: true, ledger.SavingsGoalPurchase: true, ledger.OpeningBalance: true,
}

// Correction holds the corrected values of a transaction.
type Correction struct {
	Amount      money.Amount
	Description string
	CategoryID  ids.UUID
	Date        time.Time
	Reason      string
}

// Correct reverses a transaction and posts a corrected replacement atomically (parents only).
func (s *Service) Correct(ctx context.Context, p authz.Principal, original ids.UUID, c Correction, key string) (ledger.Transaction, error) {
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		orig, err := s.Ledger.Get(ctx, tx, p.FamilyID, original)
		if err != nil {
			return err
		}
		if !p.CanAccessChild(orig.ChildID) {
			return db.ErrNotFound
		}
		if err := p.Require(authz.CorrectTransactions, orig.ChildID); err != nil {
			return err
		}
		if !correctable[orig.Type] {
			return ErrNotCorrectable
		}
		if err := categories.Validate(ctx, tx, p.FamilyID, c.CategoryID); err != nil {
			return err
		}
		actor := ledger.Actor{UserID: p.UserID}
		rev, _, err := s.Ledger.Reverse(ctx, tx, p.FamilyID, original, actor, c.Reason, key+":reversal")
		if err != nil {
			return err
		}
		if c.Date.IsZero() {
			c.Date = orig.EffectiveDate
		}
		t, created, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: p.FamilyID, ChildID: orig.ChildID, Type: orig.Type,
			Amount: c.Amount, Source: orig.Source, Dest: orig.Dest, EffectiveDate: c.Date, Actor: actor,
			Description: c.Description, Notes: orig.Notes, CategoryID: c.CategoryID, SavingsGoalID: orig.SavingsGoalID,
			OriginalID: orig.ID, IdempotencyKey: key + ":replacement"})
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		if err := audited(ctx, tx, p, rev, "ledger.reversal"); err != nil {
			return err
		}
		return audited(ctx, tx, p, t, "ledger.correction")
	})
	return out, err
}
