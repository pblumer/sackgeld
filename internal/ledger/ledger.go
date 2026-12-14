package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Service posts and reads ledger transactions.
type Service struct {
	Clock clock.Clock
}

// New returns a ledger service.
func New(c clock.Clock) *Service { return &Service{Clock: c} }

type lockedAccount struct {
	id       ids.UUID
	childID  ids.UUID
	kind     AccountKind
	balance  money.Amount
	currency money.Currency
	goalID   ids.UUID
}

// lockAccounts locks the given accounts (FOR UPDATE, in id order to avoid
// deadlocks) and verifies they belong to the family.
func lockAccounts(ctx context.Context, q db.Querier, family ids.UUID, accts ...ids.UUID) (map[ids.UUID]lockedAccount, error) {
	rows, err := q.Query(ctx, `SELECT id, child_id, kind, balance, currency, savings_goal_id FROM accounts
		WHERE family_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, family, accts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ids.UUID]lockedAccount{}
	for rows.Next() {
		var a lockedAccount
		var cur string
		if err := rows.Scan(&a.id, &a.childID, &a.kind, &a.balance, &cur, &a.goalID); err != nil {
			return nil, err
		}
		a.currency = money.Currency(strings.TrimSpace(cur))
		out[a.id] = a
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range accts {
		if _, ok := out[id]; !ok {
			return nil, ErrInvalidAccounts
		}
	}
	return out, nil
}

// reserved returns the sum of active reservations on an account, excluding one reservation.
func reserved(ctx context.Context, q db.Querier, account, exclude ids.UUID) (money.Amount, error) {
	var r money.Amount
	err := q.QueryRow(ctx, `SELECT coalesce(sum(amount), 0) FROM reservations
		WHERE account_id = $1 AND status = 'active' AND ($2::uuid IS NULL OR id <> $2)`, account, exclude).Scan(&r)
	return r, err
}

// Available returns balance minus active reservations for an account.
// Callers that act on the result must hold the account lock (use within Post or LockForReservation).
func Available(ctx context.Context, q db.Querier, account ids.UUID) (money.Amount, error) {
	var bal money.Amount
	if err := q.QueryRow(ctx, `SELECT balance FROM accounts WHERE id = $1`, account).Scan(&bal); err != nil {
		return 0, db.NotFound(err)
	}
	r, err := reserved(ctx, q, account, ids.UUID{})
	if err != nil {
		return 0, err
	}
	return bal - r, nil
}

// LockForReservation locks an asset account and returns its unreserved balance.
// Used when creating reservations so that concurrent approvals cannot over-reserve.
func LockForReservation(ctx context.Context, tx pgx.Tx, family, account ids.UUID) (money.Amount, AccountKind, error) {
	accs, err := lockAccounts(ctx, tx, family, account)
	if err != nil {
		return 0, "", err
	}
	a := accs[account]
	r, err := reserved(ctx, tx, account, ids.UUID{})
	if err != nil {
		return 0, "", err
	}
	return a.balance - r, a.kind, nil
}

func validateText(desc, notes string) error {
	if strings.TrimSpace(desc) == "" || utf8.RuneCountInString(desc) > 120 {
		return ErrInvalidDescription
	}
	if utf8.RuneCountInString(notes) > 500 {
		return fmt.Errorf("notes too long")
	}
	return nil
}

// Post commits a transaction within tx. It is idempotent per (family, IdempotencyKey):
// repeating an identical request returns the existing transaction with created=false.
func (s *Service) Post(ctx context.Context, tx pgx.Tx, r PostRequest) (Transaction, bool, error) {
	if r.Currency == "" {
		r.Currency = money.CHF
	}
	if err := money.ValidateCurrency(r.Currency); err != nil {
		return Transaction{}, false, err
	}
	if err := money.ValidateTransaction(r.Amount); err != nil {
		return Transaction{}, false, err
	}
	r.Description = strings.TrimSpace(r.Description)
	if err := validateText(r.Description, r.Notes); err != nil {
		return Transaction{}, false, err
	}
	if r.IdempotencyKey == "" || len(r.IdempotencyKey) > 200 {
		return Transaction{}, false, fmt.Errorf("idempotency key required")
	}
	if !r.FamilyID.Valid || !r.ChildID.Valid || !r.Source.Valid || !r.Dest.Valid || r.Source == r.Dest {
		return Transaction{}, false, ErrInvalidAccounts
	}
	// System transactions may carry an attributed user (e.g. the parent owning a
	// recurring pocket money rule); user transactions always have one.
	if !r.Actor.System && !r.Actor.UserID.Valid {
		return Transaction{}, false, fmt.Errorf("actor required")
	}
	if r.EffectiveDate.IsZero() {
		r.EffectiveDate = s.Clock.Now()
	}
	r.EffectiveDate = time.Date(r.EffectiveDate.Year(), r.EffectiveDate.Month(), r.EffectiveDate.Day(), 0, 0, 0, 0, time.UTC)
	// Allow one day of slack for time zones; strictly future-dated records are rejected.
	if r.EffectiveDate.After(s.Clock.Now().Add(24 * time.Hour)) {
		return Transaction{}, false, ErrFutureDate
	}
	rl, ok := rules[r.Type]
	if !ok {
		return Transaction{}, false, ErrInvalidType
	}

	// Lock involved accounts first; this serialises concurrent writers on the same accounts,
	// including concurrent retries with the same idempotency key.
	accs, err := lockAccounts(ctx, tx, r.FamilyID, r.Source, r.Dest)
	if err != nil {
		return Transaction{}, false, err
	}
	src, dst := accs[r.Source], accs[r.Dest]

	// Idempotency: an existing transaction with the same key wins.
	if existing, err := s.byKey(ctx, tx, r.FamilyID, r.IdempotencyKey); err == nil {
		if existing.Type != r.Type || existing.Amount != r.Amount || existing.Source != r.Source || existing.Dest != r.Dest || existing.ChildID != r.ChildID {
			return Transaction{}, false, ErrIdempotencyConflict
		}
		return existing, false, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return Transaction{}, false, err
	}

	class := rl.class
	if r.Type == Reversal {
		if !r.OriginalID.Valid {
			return Transaction{}, false, ErrNotReversible
		}
		orig, err := s.Get(ctx, tx, r.FamilyID, r.OriginalID)
		if err != nil {
			return Transaction{}, false, err
		}
		if orig.Source != r.Dest || orig.Dest != r.Source || orig.Amount != r.Amount || orig.ChildID != r.ChildID {
			return Transaction{}, false, ErrInvalidAccounts
		}
		class = orig.Class
	} else {
		if !allowed(rl.src, src.kind) || !allowed(rl.dst, dst.kind) {
			return Transaction{}, false, ErrInvalidAccounts
		}
		if r.Type == CashAdjustment && (src.kind == dst.kind) {
			return Transaction{}, false, ErrInvalidAccounts
		}
	}
	for _, a := range []lockedAccount{src, dst} {
		if a.currency != r.Currency {
			return Transaction{}, false, ErrInvalidAccounts
		}
		if a.kind.IsAsset() && a.childID != r.ChildID {
			return Transaction{}, false, ErrInvalidAccounts
		}
	}
	if r.SavingsGoalID.Valid {
		if (src.kind == Savings && src.goalID != r.SavingsGoalID) && (dst.kind == Savings && dst.goalID != r.SavingsGoalID) {
			return Transaction{}, false, ErrInvalidAccounts
		}
	} else if src.kind == Savings {
		r.SavingsGoalID = src.goalID
	} else if dst.kind == Savings {
		r.SavingsGoalID = dst.goalID
	}

	// Child asset accounts must never become negative, and reserved money must not be
	// used by unrelated operations.
	if src.kind.IsAsset() {
		if src.balance < r.Amount {
			return Transaction{}, false, ErrInsufficientFunds
		}
		res, err := reserved(ctx, tx, src.id, r.ConsumeReservation)
		if err != nil {
			return Transaction{}, false, err
		}
		if src.balance-res < r.Amount {
			return Transaction{}, false, ErrFundsReserved
		}
	}

	id := ids.New()
	origin := "user"
	if r.Actor.System {
		origin = "system"
	}
	_, err = tx.Exec(ctx, `INSERT INTO ledger_transactions
		(id, family_id, child_id, type, classification, currency, amount, effective_date, actor_id, origin,
		 entered_by_child, description, notes, category_id, source_account_id, dest_account_id,
		 savings_goal_id, request_id, original_id, allowance_occurrence_id, idempotency_key, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)`,
		id, r.FamilyID, r.ChildID, string(r.Type), string(class), string(r.Currency), int64(r.Amount),
		r.EffectiveDate, r.Actor.UserID, origin, r.Actor.Child, r.Description, r.Notes, r.CategoryID,
		r.Source, r.Dest, r.SavingsGoalID, r.RequestID, r.OriginalID, r.OccurrenceID, r.IdempotencyKey,
		s.Clock.Now())
	if err != nil {
		if db.IsUniqueViolation(err, "ledger_tx_single_reversal_uq") {
			return Transaction{}, false, ErrAlreadyReversed
		}
		return Transaction{}, false, fmt.Errorf("insert transaction: %w", err)
	}
	// Debit the source first so that the non-negativity constraint is evaluated on the real balance.
	if _, err := tx.Exec(ctx, `INSERT INTO ledger_postings (transaction_id, family_id, account_id, amount, currency)
		VALUES ($1, $2, $3, $4, $6), ($1, $2, $5, $7, $6)`,
		id, r.FamilyID, r.Source, -int64(r.Amount), r.Dest, string(r.Currency), int64(r.Amount)); err != nil {
		if db.IsCheckViolation(err) {
			return Transaction{}, false, ErrInsufficientFunds
		}
		return Transaction{}, false, fmt.Errorf("insert postings: %w", err)
	}
	t, err := s.Get(ctx, tx, r.FamilyID, id)
	return t, true, err
}

const txSelect = `SELECT t.id, t.family_id, t.child_id, t.type, t.classification, t.currency, t.amount,
	t.effective_date, t.created_at, t.actor_id, coalesce(u.display_name, ''), t.origin, t.entered_by_child,
	t.description, t.notes, t.category_id, t.source_account_id, t.dest_account_id, sa.kind, da.kind,
	t.savings_goal_id, t.request_id, t.original_id, t.idempotency_key
	FROM ledger_transactions t
	JOIN accounts sa ON sa.id = t.source_account_id
	JOIN accounts da ON da.id = t.dest_account_id
	LEFT JOIN users u ON u.id = t.actor_id`

func scanTx(row pgx.Row) (Transaction, error) {
	var t Transaction
	var cur, typ, class, sk, dk string
	err := row.Scan(&t.ID, &t.FamilyID, &t.ChildID, &typ, &class, &cur, &t.Amount, &t.EffectiveDate, &t.CreatedAt,
		&t.ActorID, &t.ActorName, &t.Origin, &t.EnteredByChild, &t.Description, &t.Notes, &t.CategoryID,
		&t.Source, &t.Dest, &sk, &dk, &t.SavingsGoalID, &t.RequestID, &t.OriginalID, &t.IdempotencyKey)
	if err != nil {
		return t, db.NotFound(err)
	}
	t.Type, t.Class, t.Currency = Type(typ), Classification(class), money.Currency(strings.TrimSpace(cur))
	t.SourceKind, t.DestKind = AccountKind(sk), AccountKind(dk)
	if t.DestKind.IsAsset() {
		t.WealthDelta += t.Amount
	}
	if t.SourceKind.IsAsset() {
		t.WealthDelta -= t.Amount
	}
	return t, nil
}

// Get returns one transaction of the family.
func (s *Service) Get(ctx context.Context, q db.Querier, family, id ids.UUID) (Transaction, error) {
	return scanTx(q.QueryRow(ctx, txSelect+` WHERE t.family_id = $1 AND t.id = $2`, family, id))
}

func (s *Service) byKey(ctx context.Context, q db.Querier, family ids.UUID, key string) (Transaction, error) {
	return scanTx(q.QueryRow(ctx, txSelect+` WHERE t.family_id = $1 AND t.idempotency_key = $2`, family, key))
}

// ReversalOf returns the reversal of a transaction, if any.
func (s *Service) ReversalOf(ctx context.Context, q db.Querier, family, id ids.UUID) (Transaction, error) {
	return scanTx(q.QueryRow(ctx, txSelect+` WHERE t.family_id = $1 AND t.original_id = $2 AND t.type = 'reversal'`, family, id))
}

// Related returns transactions referencing id (refunds, reversals).
func (s *Service) Related(ctx context.Context, q db.Querier, family, id ids.UUID) ([]Transaction, error) {
	rows, err := q.Query(ctx, txSelect+` WHERE t.family_id = $1 AND t.original_id = $2 ORDER BY t.created_at`, family, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transaction
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Reverse posts a full reversal of original. A transaction can be reversed once;
// reversals themselves and transactions with active refunds cannot be reversed.
func (s *Service) Reverse(ctx context.Context, tx pgx.Tx, family, original ids.UUID, actor Actor, reason string, key string) (Transaction, bool, error) {
	orig, err := s.Get(ctx, tx, family, original)
	if err != nil {
		return Transaction{}, false, err
	}
	if orig.Type == Reversal {
		return Transaction{}, false, ErrNotReversible
	}
	if existing, err := s.ReversalOf(ctx, tx, family, original); err == nil {
		if existing.IdempotencyKey == key {
			return existing, false, nil
		}
		return Transaction{}, false, ErrAlreadyReversed
	}
	refunded, err := s.refunded(ctx, tx, family, original)
	if err != nil {
		return Transaction{}, false, err
	}
	if refunded > 0 {
		return Transaction{}, false, ErrNotReversible
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		reason = orig.Description
	}
	if utf8.RuneCountInString(reason) > 120 {
		reason = string([]rune(reason)[:120])
	}
	return s.Post(ctx, tx, PostRequest{
		FamilyID: family, ChildID: orig.ChildID, Type: Reversal, Amount: orig.Amount, Currency: orig.Currency,
		Source: orig.Dest, Dest: orig.Source, EffectiveDate: s.Clock.Now(), Actor: actor,
		Description: reason, CategoryID: orig.CategoryID, OriginalID: orig.ID,
		SavingsGoalID: orig.SavingsGoalID, IdempotencyKey: key,
	})
}

// refunded returns the net refunded amount of an expense (refunds that were not reversed).
func (s *Service) refunded(ctx context.Context, q db.Querier, family, original ids.UUID) (money.Amount, error) {
	var sum money.Amount
	err := q.QueryRow(ctx, `SELECT coalesce(sum(r.amount), 0) FROM ledger_transactions r
		WHERE r.family_id = $1 AND r.original_id = $2 AND r.type = 'refund'
		AND NOT EXISTS (SELECT 1 FROM ledger_transactions v WHERE v.original_id = r.id AND v.type = 'reversal')`,
		family, original).Scan(&sum)
	return sum, err
}

// Refundable returns how much of an expense can still be refunded.
func (s *Service) Refundable(ctx context.Context, q db.Querier, family, original ids.UUID) (money.Amount, error) {
	orig, err := s.Get(ctx, q, family, original)
	if err != nil {
		return 0, err
	}
	if !IsExpenseType(orig.Type) {
		return 0, nil
	}
	if _, err := s.ReversalOf(ctx, q, family, original); err == nil {
		return 0, nil
	}
	r, err := s.refunded(ctx, q, family, original)
	if err != nil {
		return 0, err
	}
	return orig.Amount - r, nil
}

// Refund posts a (partial) refund of an expense back into the account it was paid from.
func (s *Service) Refund(ctx context.Context, tx pgx.Tx, family, original ids.UUID, amount money.Amount, external, dest ids.UUID, actor Actor, desc, key string) (Transaction, bool, error) {
	orig, err := s.Get(ctx, tx, family, original)
	if err != nil {
		return Transaction{}, false, err
	}
	if !IsExpenseType(orig.Type) {
		return Transaction{}, false, ErrNotRefundable
	}
	// Lock the original's paying account to serialise concurrent refunds.
	if _, err := lockAccounts(ctx, tx, family, orig.Source); err != nil {
		return Transaction{}, false, err
	}
	if existing, err := s.byKey(ctx, tx, family, key); err == nil {
		return existing, false, nil
	}
	left, err := s.Refundable(ctx, tx, family, original)
	if err != nil {
		return Transaction{}, false, err
	}
	if amount <= 0 || amount > left {
		return Transaction{}, false, ErrRefundExceeds
	}
	if strings.TrimSpace(desc) == "" {
		desc = orig.Description
	}
	if !dest.Valid {
		dest = orig.Source
	}
	return s.Post(ctx, tx, PostRequest{
		FamilyID: family, ChildID: orig.ChildID, Type: Refund, Amount: amount, Currency: orig.Currency,
		Source: external, Dest: dest, EffectiveDate: s.Clock.Now(), Actor: actor,
		Description: desc, CategoryID: orig.CategoryID, OriginalID: orig.ID, SavingsGoalID: orig.SavingsGoalID,
		IdempotencyKey: key,
	})
}
