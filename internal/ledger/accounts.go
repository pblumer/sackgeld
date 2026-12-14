package ledger

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Account is a ledger account.
type Account struct {
	ID       ids.UUID
	FamilyID ids.UUID
	ChildID  ids.UUID
	Kind     AccountKind
	GoalID   ids.UUID
	Balance  money.Amount
	Reserved money.Amount
	Currency money.Currency
}

// Available is the unreserved balance.
func (a Account) Available() money.Amount { return a.Balance - a.Reserved }

// CreateFamilyAccounts creates the system counterparty accounts of a family.
func CreateFamilyAccounts(ctx context.Context, q db.Querier, family ids.UUID) error {
	_, err := q.Exec(ctx, `INSERT INTO accounts (id, family_id, kind) VALUES ($1, $3, 'external'), ($2, $3, 'adjustment')`,
		ids.New(), ids.New(), family)
	return err
}

// CreateChildAccounts creates the pocket money account and cash wallet of a child.
func CreateChildAccounts(ctx context.Context, q db.Querier, family, child ids.UUID) error {
	_, err := q.Exec(ctx, `INSERT INTO accounts (id, family_id, child_id, kind) VALUES ($1, $3, $4, 'pocket'), ($2, $3, $4, 'cash')`,
		ids.New(), ids.New(), family, child)
	return err
}

// CreateSavingsAccount creates the savings pot of a goal.
func CreateSavingsAccount(ctx context.Context, q db.Querier, family, child, goal ids.UUID) (ids.UUID, error) {
	id := ids.New()
	_, err := q.Exec(ctx, `INSERT INTO accounts (id, family_id, child_id, kind, savings_goal_id) VALUES ($1, $2, $3, 'savings', $4)`,
		id, family, child, goal)
	return id, err
}

// SystemAccount returns the family's system account of the given kind.
func SystemAccount(ctx context.Context, q db.Querier, family ids.UUID, kind AccountKind) (ids.UUID, error) {
	var id ids.UUID
	err := q.QueryRow(ctx, `SELECT id FROM accounts WHERE family_id = $1 AND child_id IS NULL AND kind = $2`, family, string(kind)).Scan(&id)
	return id, db.NotFound(err)
}

// ChildAccount returns the child's pocket or cash account.
func ChildAccount(ctx context.Context, q db.Querier, family, child ids.UUID, kind AccountKind) (ids.UUID, error) {
	var id ids.UUID
	err := q.QueryRow(ctx, `SELECT id FROM accounts WHERE family_id = $1 AND child_id = $2 AND kind = $3`, family, child, string(kind)).Scan(&id)
	return id, db.NotFound(err)
}

// GoalAccount returns the savings pot of a goal.
func GoalAccount(ctx context.Context, q db.Querier, family, goal ids.UUID) (ids.UUID, error) {
	var id ids.UUID
	err := q.QueryRow(ctx, `SELECT id FROM accounts WHERE family_id = $1 AND savings_goal_id = $2`, family, goal).Scan(&id)
	return id, db.NotFound(err)
}

// Accounts returns all asset accounts of a child including reserved amounts.
func Accounts(ctx context.Context, q db.Querier, family, child ids.UUID) ([]Account, error) {
	rows, err := q.Query(ctx, `SELECT a.id, a.family_id, a.child_id, a.kind, a.savings_goal_id, a.balance,
		coalesce((SELECT sum(r.amount) FROM reservations r WHERE r.account_id = a.id AND r.status = 'active'), 0), a.currency
		FROM accounts a WHERE a.family_id = $1 AND a.child_id = $2 ORDER BY a.kind, a.created_at`, family, child)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		var kind, cur string
		if err := rows.Scan(&a.ID, &a.FamilyID, &a.ChildID, &kind, &a.GoalID, &a.Balance, &a.Reserved, &cur); err != nil {
			return nil, err
		}
		a.Kind, a.Currency = AccountKind(kind), money.Currency(strings.TrimSpace(cur))
		out = append(out, a)
	}
	return out, rows.Err()
}

// Balances summarises a child's financial position.
type Balances struct {
	Pocket          money.Amount
	PocketReserved  money.Amount
	Cash            money.Amount
	Savings         money.Amount
	SavingsReserved money.Amount
	PocketAccount   ids.UUID
	CashAccount     ids.UUID
}

// Total is total wealth = pocket + cash + all savings pots. Reservations are not
// additional assets and are not subtracted.
func (b Balances) Total() money.Amount { return b.Pocket + b.Cash + b.Savings }

// FreePocket is the unreserved parent-managed money.
func (b Balances) FreePocket() money.Amount { return b.Pocket - b.PocketReserved }

// Free is freely available money: unreserved pocket money plus physical cash.
func (b Balances) Free() money.Amount { return b.FreePocket() + b.Cash }

// Reserved is the total amount reserved for approved requests.
func (b Balances) Reserved() money.Amount { return b.PocketReserved + b.SavingsReserved }

// ChildBalances computes the balances of a child.
func ChildBalances(ctx context.Context, q db.Querier, family, child ids.UUID) (Balances, error) {
	accs, err := Accounts(ctx, q, family, child)
	if err != nil {
		return Balances{}, err
	}
	var b Balances
	for _, a := range accs {
		switch a.Kind {
		case Pocket:
			b.Pocket, b.PocketReserved, b.PocketAccount = a.Balance, a.Reserved, a.ID
		case Cash:
			b.Cash, b.CashAccount = a.Balance, a.ID
		case Savings:
			b.Savings += a.Balance
			b.SavingsReserved += a.Reserved
		}
	}
	if !b.PocketAccount.Valid {
		return b, db.ErrNotFound
	}
	return b, nil
}

// Filter restricts a transaction listing.
type Filter struct {
	From, To   time.Time
	AccountID  ids.UUID
	Types      []Type
	Class      Classification
	CategoryID ids.UUID
	ActorID    ids.UUID
	GoalID     ids.UUID
	Query      string
	Limit      int
	Offset     int
}

// List returns a child's transactions, newest first. The listing is bounded by Limit (max 200).
func (s *Service) List(ctx context.Context, q db.Querier, family, child ids.UUID, f Filter) ([]Transaction, bool, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	types := []string{}
	for _, t := range f.Types {
		types = append(types, string(t))
	}
	var from, to *time.Time
	if !f.From.IsZero() {
		from = &f.From
	}
	if !f.To.IsZero() {
		to = &f.To
	}
	query := strings.TrimSpace(f.Query)
	rows, err := q.Query(ctx, txSelect+` WHERE t.family_id = $1 AND t.child_id = $2
		AND ($3::date IS NULL OR t.effective_date >= $3)
		AND ($4::date IS NULL OR t.effective_date <= $4)
		AND ($5::uuid IS NULL OR t.source_account_id = $5 OR t.dest_account_id = $5)
		AND (cardinality($6::text[]) = 0 OR t.type = ANY($6))
		AND ($7 = '' OR t.classification = $7)
		AND ($8::uuid IS NULL OR t.category_id = $8)
		AND ($9::uuid IS NULL OR t.actor_id = $9)
		AND ($10::uuid IS NULL OR t.savings_goal_id = $10)
		AND ($11 = '' OR t.description ILIKE '%' || $11 || '%' OR t.notes ILIKE '%' || $11 || '%')
		ORDER BY t.effective_date DESC, t.created_at DESC, t.id DESC
		LIMIT $12 OFFSET $13`,
		family, child, from, to, f.AccountID, types, string(f.Class), f.CategoryID, f.ActorID, f.GoalID,
		escapeLike(query), f.Limit+1, f.Offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []Transaction
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, t)
	}
	more := len(out) > f.Limit
	if more {
		out = out[:f.Limit]
	}
	return out, more, rows.Err()
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// WithTx is a convenience alias used by services.
type WithTx = func(tx pgx.Tx) error
