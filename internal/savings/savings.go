// Package savings implements savings goals with their savings pots, manual and
// automatic contributions, forecasts, the savings calculator and the wish list.
package savings

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Goal states.
const (
	Active    = "active"
	Paused    = "paused"
	Achieved  = "achieved"
	Purchased = "purchased"
	Archived  = "archived"
)

// Icons selectable for goals and wishes.
var Icons = []string{"star", "bike", "gamepad", "headphones", "ball", "book", "music", "camera", "plane", "gift", "shirt", "heart"}

// Errors.
var (
	ErrInvalid        = errors.New("invalid savings goal")
	ErrClosed         = errors.New("savings goal is closed")
	ErrHasBalance     = errors.New("savings goal still holds money")
	ErrHasReservation = errors.New("savings goal has an approved request")
	ErrInvalidLink    = errors.New("invalid link")
)

// Goal is a savings goal with its derived balance.
type Goal struct {
	ID          ids.UUID
	ChildID     ids.UUID
	AccountID   ids.UUID
	Name        string
	Description string
	Target      money.Amount
	TargetDate  *time.Time
	Icon        string
	Priority    int
	State       string
	CreatedAt   time.Time
	AchievedAt  *time.Time
	Saved       money.Amount
	Reserved    money.Amount
	AutoRules   []AutoRule
}

// Closed reports whether the goal is purchased or archived.
func (g Goal) Closed() bool { return g.State == Purchased || g.State == Archived }

// Remaining is the amount still missing.
func (g Goal) Remaining() money.Amount { return max(g.Target-g.Saved, 0) }

// AutoRule is an automatic savings allocation rule.
type AutoRule struct {
	ID              ids.UUID
	GoalID          ids.UUID
	AllowanceRuleID ids.UUID
	Percent         bool
	Value           int64
	Priority        int
	Active          bool
}

// Service manages savings.
type Service struct {
	Pool   *pgxpool.Pool
	Ledger *ledger.Service
	Clock  clock.Clock
}

// GoalInput is the input to create or edit a goal.
type GoalInput struct {
	Name        string
	Description string
	Target      money.Amount
	TargetDate  *time.Time
	Icon        string
	Priority    int
}

func validIcon(icon string) string {
	for _, i := range Icons {
		if i == icon {
			return icon
		}
	}
	return "star"
}

func (in *GoalInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 60 || utf8.RuneCountInString(in.Description) > 500 {
		return ErrInvalid
	}
	if err := money.ValidateTransaction(in.Target); err != nil {
		return err
	}
	if in.Priority < 0 || in.Priority > 1000 {
		in.Priority = 100
	}
	in.Icon = validIcon(in.Icon)
	return nil
}

func record(ctx context.Context, q db.Querier, p authz.Principal, action string, target ids.UUID, details map[string]any) error {
	return audit.Record(ctx, q, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
		Action: action, TargetType: "savings_goal", TargetID: ids.String(target), Details: details})
}

// Create creates a goal and its savings pot. Children manage their own goals.
func (s *Service) Create(ctx context.Context, p authz.Principal, child ids.UUID, in GoalInput) (ids.UUID, error) {
	if err := p.Require(authz.ManageSavingsOwn, child); err != nil {
		return ids.UUID{}, err
	}
	if err := in.validate(); err != nil {
		return ids.UUID{}, err
	}
	id := ids.New()
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO savings_goals (id, family_id, child_id, name, description, target_amount, target_date, icon, priority, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, p.FamilyID, child, in.Name, in.Description, int64(in.Target), in.TargetDate, in.Icon, in.Priority, p.UserID); err != nil {
			return err
		}
		if _, err := ledger.CreateSavingsAccount(ctx, tx, p.FamilyID, child, id); err != nil {
			return err
		}
		return record(ctx, tx, p, "savings_goal.create", id, map[string]any{"target": int64(in.Target)})
	})
	return id, err
}

// Update edits a goal's descriptive fields and target.
func (s *Service) Update(ctx context.Context, p authz.Principal, goal ids.UUID, in GoalInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := s.lockGoal(ctx, tx, p, goal)
		if err != nil {
			return err
		}
		if g.Closed() {
			return ErrClosed
		}
		if _, err := tx.Exec(ctx, `UPDATE savings_goals SET name=$2, description=$3, target_amount=$4, target_date=$5, icon=$6, priority=$7 WHERE id=$1`,
			goal, in.Name, in.Description, int64(in.Target), in.TargetDate, in.Icon, in.Priority); err != nil {
			return err
		}
		if err := s.refreshState(ctx, tx, p.FamilyID, goal); err != nil {
			return err
		}
		return record(ctx, tx, p, "savings_goal.update", goal, nil)
	})
}

const goalSelect = `SELECT g.id, g.child_id, a.id, g.name, g.description, g.target_amount, g.target_date, g.icon, g.priority, g.state,
	g.created_at, g.achieved_at, a.balance,
	coalesce((SELECT sum(r.amount) FROM reservations r WHERE r.account_id = a.id AND r.status = 'active'), 0)
	FROM savings_goals g JOIN accounts a ON a.savings_goal_id = g.id`

func scanGoal(row pgx.Row) (Goal, error) {
	var g Goal
	err := row.Scan(&g.ID, &g.ChildID, &g.AccountID, &g.Name, &g.Description, &g.Target, &g.TargetDate, &g.Icon, &g.Priority, &g.State,
		&g.CreatedAt, &g.AchievedAt, &g.Saved, &g.Reserved)
	return g, db.NotFound(err)
}

// List returns the child's goals; closed goals only when includeClosed.
func (s *Service) List(ctx context.Context, p authz.Principal, child ids.UUID, includeClosed bool) ([]Goal, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, goalSelect+` WHERE g.family_id = $1 AND g.child_id = $2 AND ($3 OR g.state NOT IN ('purchased','archived'))
		ORDER BY (g.state IN ('purchased','archived')), g.priority, g.created_at`, p.FamilyID, child, includeClosed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Goal
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].AutoRules, err = s.autoRules(ctx, s.Pool, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns one goal visible to the principal.
func (s *Service) Get(ctx context.Context, p authz.Principal, goal ids.UUID) (Goal, error) {
	g, err := scanGoal(s.Pool.QueryRow(ctx, goalSelect+` WHERE g.family_id = $1 AND g.id = $2`, p.FamilyID, goal))
	if err != nil {
		return g, err
	}
	if !p.CanAccessChild(g.ChildID) {
		return Goal{}, db.ErrNotFound
	}
	g.AutoRules, err = s.autoRules(ctx, s.Pool, goal)
	return g, err
}

func (s *Service) lockGoal(ctx context.Context, tx pgx.Tx, p authz.Principal, goal ids.UUID) (Goal, error) {
	var child ids.UUID
	if err := tx.QueryRow(ctx, `SELECT child_id FROM savings_goals WHERE family_id = $1 AND id = $2 FOR UPDATE`, p.FamilyID, goal).Scan(&child); err != nil {
		return Goal{}, db.NotFound(err)
	}
	if !p.CanAccessChild(child) {
		return Goal{}, db.ErrNotFound
	}
	if err := p.Require(authz.ManageSavingsOwn, child); err != nil {
		return Goal{}, err
	}
	return scanGoal(tx.QueryRow(ctx, goalSelect+` WHERE g.id = $1`, goal))
}

func (s *Service) autoRules(ctx context.Context, q db.Querier, goal ids.UUID) ([]AutoRule, error) {
	rows, err := q.Query(ctx, `SELECT id, goal_id, allowance_rule_id, kind = 'percent', value, priority, active
		FROM savings_allocation_rules WHERE goal_id = $1 ORDER BY priority, created_at, id`, goal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutoRule
	for rows.Next() {
		var r AutoRule
		if err := rows.Scan(&r.ID, &r.GoalID, &r.AllowanceRuleID, &r.Percent, &r.Value, &r.Priority, &r.Active); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// refreshState moves a goal between active and achieved based on its balance and
// returns whether it was newly achieved.
func (s *Service) refreshState(ctx context.Context, tx pgx.Tx, family, goal ids.UUID) error {
	_, err := s.updateAchieved(ctx, tx, family, goal)
	return err
}

func (s *Service) updateAchieved(ctx context.Context, tx pgx.Tx, family, goal ids.UUID) (bool, error) {
	var newly bool
	err := tx.QueryRow(ctx, `WITH g AS (
			SELECT g.id, g.state, g.target_amount, a.balance FROM savings_goals g JOIN accounts a ON a.savings_goal_id = g.id
			WHERE g.family_id = $1 AND g.id = $2)
		UPDATE savings_goals sg SET
			state = CASE WHEN g.balance >= g.target_amount AND g.state IN ('active','paused') THEN 'achieved'
			             WHEN g.balance < g.target_amount AND g.state = 'achieved' THEN 'active'
			             ELSE g.state END,
			achieved_at = CASE WHEN g.balance >= g.target_amount AND g.state IN ('active','paused') THEN now()
			                   WHEN g.balance < g.target_amount AND g.state = 'achieved' THEN NULL
			                   ELSE sg.achieved_at END
		FROM g WHERE sg.id = g.id
		RETURNING g.state <> 'achieved' AND sg.state = 'achieved'`, family, goal).Scan(&newly)
	return newly, db.NotFound(err)
}

// AfterBalanceChange updates the goal state after money moved into or out of its pot
// and emits a "goal reached" notification when the target is newly reached.
func (s *Service) AfterBalanceChange(ctx context.Context, tx pgx.Tx, family, child, goal ids.UUID) error {
	newly, err := s.updateAchieved(ctx, tx, family, goal)
	if err != nil || !newly {
		return err
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM savings_goals WHERE id = $1`, goal).Scan(&name); err != nil {
		return err
	}
	return notifications.Enqueue(ctx, tx, notifications.Event{Kind: notifications.GoalReached, FamilyID: family,
		ChildID: ids.String(child), Audience: "both", Params: map[string]any{"goal": name}, Link: "/goals/" + ids.String(goal)})
}

// Contribute transfers money from the pocket money account into the goal's pot.
func (s *Service) Contribute(ctx context.Context, p authz.Principal, goal ids.UUID, amount money.Amount, key string) (ledger.Transaction, error) {
	return s.move(ctx, p, goal, amount, key, true)
}

// Withdraw releases saved money back to the pocket money account.
func (s *Service) Withdraw(ctx context.Context, p authz.Principal, goal ids.UUID, amount money.Amount, key string) (ledger.Transaction, error) {
	return s.move(ctx, p, goal, amount, key, false)
}

func (s *Service) move(ctx context.Context, p authz.Principal, goal ids.UUID, amount money.Amount, key string, in bool) (ledger.Transaction, error) {
	var out ledger.Transaction
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := s.lockGoal(ctx, tx, p, goal)
		if err != nil {
			return err
		}
		if g.Closed() || (in && g.State == Paused) {
			return ErrClosed
		}
		pocket, err := ledger.ChildAccount(ctx, tx, p.FamilyID, g.ChildID, ledger.Pocket)
		if err != nil {
			return err
		}
		req := ledger.PostRequest{FamilyID: p.FamilyID, ChildID: g.ChildID, Amount: amount, SavingsGoalID: goal,
			Actor: ledger.Actor{UserID: p.UserID, Child: p.IsChild()}, IdempotencyKey: key, Description: g.Name}
		if in {
			req.Type, req.Source, req.Dest = ledger.SavingsContribution, pocket, g.AccountID
		} else {
			req.Type, req.Source, req.Dest = ledger.SavingsWithdrawal, g.AccountID, pocket
		}
		t, created, err := s.Ledger.Post(ctx, tx, req)
		if err != nil {
			return err
		}
		out = t
		if !created {
			return nil
		}
		if err := record(ctx, tx, p, "ledger."+string(req.Type), goal, map[string]any{"amount": int64(amount)}); err != nil {
			return err
		}
		return s.AfterBalanceChange(ctx, tx, p.FamilyID, g.ChildID, goal)
	})
	return out, err
}

// SetPaused pauses or resumes a goal. Paused goals receive no automatic contributions.
func (s *Service) SetPaused(ctx context.Context, p authz.Principal, goal ids.UUID, paused bool) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := s.lockGoal(ctx, tx, p, goal)
		if err != nil {
			return err
		}
		if g.Closed() {
			return ErrClosed
		}
		state := Active
		if paused {
			state = Paused
		}
		if g.State == Achieved && !paused {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE savings_goals SET state = $2 WHERE id = $1`, goal, state); err != nil {
			return err
		}
		if !paused {
			if err := s.refreshState(ctx, tx, p.FamilyID, goal); err != nil {
				return err
			}
		}
		return record(ctx, tx, p, "savings_goal."+state, goal, nil)
	})
}

// Close archives a goal or marks it purchased. Any remaining balance must be
// explicitly released: with releaseRemaining it is transferred back to the pocket
// money account in the same transaction; otherwise a non-zero balance is refused.
// Money is never deleted with a goal.
func (s *Service) Close(ctx context.Context, p authz.Principal, goal ids.UUID, state string, releaseRemaining bool, key string) error {
	if state != Archived && state != Purchased {
		return ErrInvalid
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := s.lockGoal(ctx, tx, p, goal)
		if err != nil {
			return err
		}
		if g.Closed() {
			return ErrClosed
		}
		if g.Reserved > 0 {
			return ErrHasReservation
		}
		if g.Saved > 0 {
			if !releaseRemaining {
				return ErrHasBalance
			}
			pocket, err := ledger.ChildAccount(ctx, tx, p.FamilyID, g.ChildID, ledger.Pocket)
			if err != nil {
				return err
			}
			if _, _, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: p.FamilyID, ChildID: g.ChildID,
				Type: ledger.SavingsWithdrawal, Amount: g.Saved, Source: g.AccountID, Dest: pocket, SavingsGoalID: goal,
				Actor: ledger.Actor{UserID: p.UserID, Child: p.IsChild()}, Description: g.Name, IdempotencyKey: key}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE savings_goals SET state = $2, closed_at = now() WHERE id = $1`, goal, state); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE savings_allocation_rules SET active = false WHERE goal_id = $1`, goal); err != nil {
			return err
		}
		return record(ctx, tx, p, "savings_goal."+state, goal, map[string]any{"released": int64(g.Saved)})
	})
}

// MarkPurchasedIfEmpty closes a goal as purchased after a goal purchase emptied its pot.
func MarkPurchasedIfEmpty(ctx context.Context, tx pgx.Tx, goal ids.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE savings_goals g SET state = 'purchased', closed_at = now()
		FROM accounts a WHERE a.savings_goal_id = g.id AND g.id = $1 AND a.balance = 0 AND g.state NOT IN ('purchased','archived')`, goal)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE savings_allocation_rules r SET active = false FROM savings_goals g
		WHERE g.id = r.goal_id AND g.id = $1 AND g.state = 'purchased'`, goal)
	return err
}

// SetAutoRule configures the automatic contribution of a goal from recurring pocket
// money. percent is in basis points when isPercent. A zero value removes the rule.
// allowanceRule restricts the rule to one pocket money rule (invalid: all rules).
func (s *Service) SetAutoRule(ctx context.Context, p authz.Principal, goal ids.UUID, isPercent bool, value int64, allowanceRule ids.UUID) error {
	if value < 0 || (isPercent && value > 10000) || (!isPercent && value > int64(money.MaxAllowance)) {
		return ErrInvalid
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := s.lockGoal(ctx, tx, p, goal)
		if err != nil {
			return err
		}
		if g.Closed() {
			return ErrClosed
		}
		if allowanceRule.Valid {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM allowance_rules WHERE id = $1 AND family_id = $2 AND child_id = $3)`,
				allowanceRule, p.FamilyID, g.ChildID).Scan(&ok); err != nil || !ok {
				return ErrInvalid
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM savings_allocation_rules WHERE goal_id = $1`, goal); err != nil {
			return err
		}
		if value > 0 {
			kind := "fixed"
			if isPercent {
				kind = "percent"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO savings_allocation_rules (id, family_id, child_id, goal_id, allowance_rule_id, kind, value, priority, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, ids.New(), p.FamilyID, g.ChildID, goal, allowanceRule, kind, value, g.Priority, p.UserID); err != nil {
				return err
			}
		}
		return record(ctx, tx, p, "savings_goal.auto_rule", goal, map[string]any{"percent": isPercent, "value": value})
	})
}

// ApplyAutoSavings allocates an incoming recurring pocket money payment to the child's
// automatic savings rules inside the payment's transaction (financially atomic).
// Rules are processed by goal priority, then creation time, then id.
func (s *Service) ApplyAutoSavings(ctx context.Context, tx pgx.Tx, family, child, allowanceRule ids.UUID, incoming money.Amount, date time.Time, keyPrefix string) ([]ledger.Transaction, error) {
	rows, err := tx.Query(ctx, `SELECT r.id, r.goal_id, r.kind = 'percent', r.value, a.id, g.target_amount - a.balance, g.name
		FROM savings_allocation_rules r
		JOIN savings_goals g ON g.id = r.goal_id
		JOIN accounts a ON a.savings_goal_id = g.id
		WHERE r.family_id = $1 AND r.child_id = $2 AND r.active AND g.state = 'active'
		  AND (r.allowance_rule_id IS NULL OR r.allowance_rule_id = $3)
		ORDER BY g.priority, r.priority, r.created_at, r.id`, family, child, allowanceRule)
	if err != nil {
		return nil, err
	}
	type item struct {
		rule, goal, account ids.UUID
		name                string
	}
	var items []item
	var inputs []AllocationInput
	for rows.Next() {
		var it item
		var in AllocationInput
		if err := rows.Scan(&it.rule, &it.goal, &in.Percent, &in.Value, &it.account, &in.Remaining, &it.name); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
		inputs = append(inputs, in)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	allocs := ComputeAllocations(incoming, inputs)
	pocket, err := ledger.ChildAccount(ctx, tx, family, child, ledger.Pocket)
	if err != nil {
		return nil, err
	}
	var out []ledger.Transaction
	for i, a := range allocs {
		if a <= 0 {
			continue
		}
		t, _, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: family, ChildID: child, Type: ledger.SavingsContribution,
			Amount: a, Source: pocket, Dest: items[i].account, EffectiveDate: date, Actor: ledger.Actor{System: true},
			Description: items[i].name, SavingsGoalID: items[i].goal, IdempotencyKey: fmt.Sprintf("%s:save:%s", keyPrefix, ids.String(items[i].rule))})
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		if err := s.AfterBalanceChange(ctx, tx, family, child, items[i].goal); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Forecast estimates goal completion. Planned automatic contributions take
// precedence; otherwise the average net contribution of the last 8 weeks is used.
func (s *Service) Forecast(ctx context.Context, p authz.Principal, g Goal) (Forecast, error) {
	if !p.CanAccessChild(g.ChildID) {
		return Forecast{}, authz.ErrForbidden
	}
	var planned money.Amount
	rows, err := s.Pool.Query(ctx, `SELECT r.kind = 'percent', r.value, ar.amount, ar.recurrence
		FROM savings_allocation_rules r
		JOIN allowance_rules ar ON ar.child_id = r.child_id AND (r.allowance_rule_id IS NULL OR r.allowance_rule_id = ar.id)
		WHERE r.goal_id = $1 AND r.active AND NOT ar.paused AND NOT ar.ended`, g.ID)
	if err != nil {
		return Forecast{}, err
	}
	for rows.Next() {
		var pct bool
		var value int64
		var amount money.Amount
		var rec string
		if err := rows.Scan(&pct, &value, &amount, &rec); err != nil {
			rows.Close()
			return Forecast{}, err
		}
		per := money.Amount(value)
		if pct {
			per, _ = money.Percent(amount, value)
		}
		per = min(per, amount)
		planned += WeeklyEquivalent(per, rec)
	}
	rows.Close()
	if g.State == Active && planned > 0 {
		return ComputeForecast(g.Saved, g.Target, planned, "planned"), nil
	}
	var net money.Amount
	since := s.Clock.Now().AddDate(0, 0, -56)
	if err := s.Pool.QueryRow(ctx, `SELECT coalesce(sum(CASE WHEN dest_account_id = $2 THEN amount ELSE -amount END), 0)
		FROM ledger_transactions WHERE family_id = $1 AND (dest_account_id = $2 OR source_account_id = $2)
		AND type IN ('savings_contribution','savings_withdrawal') AND effective_date >= $3`, p.FamilyID, g.AccountID, since).Scan(&net); err != nil {
		return Forecast{}, err
	}
	return ComputeForecast(g.Saved, g.Target, max(net/8, 0), "history"), nil
}

// WeeklyAllowance returns the child's expected recurring pocket money per week.
func (s *Service) WeeklyAllowance(ctx context.Context, p authz.Principal, child ids.UUID) (money.Amount, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return 0, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT amount, recurrence FROM allowance_rules WHERE family_id = $1 AND child_id = $2 AND NOT paused AND NOT ended`, p.FamilyID, child)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var total money.Amount
	for rows.Next() {
		var a money.Amount
		var r string
		if err := rows.Scan(&a, &r); err != nil {
			return 0, err
		}
		total += WeeklyEquivalent(a, r)
	}
	return total, rows.Err()
}

// ---------------------------------------------------------------------------
// Wish list
// ---------------------------------------------------------------------------

// Wish is an item the child would like, without allocated money.
type Wish struct {
	ID          ids.UUID
	ChildID     ids.UUID
	Name        string
	Price       *money.Amount
	Description string
	Link        string
	Priority    int
	Icon        string
	Status      string
	GoalID      ids.UUID
	CreatedAt   time.Time
}

// WishInput is the input to create a wish.
type WishInput struct {
	Name        string
	Price       *money.Amount
	Description string
	Link        string
	Priority    int
	Icon        string
}

// CleanLink accepts only absolute http(s) links. Links are never fetched by the server.
func CleanLink(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(s) > 500 {
		return "", ErrInvalidLink
	}
	return u.String(), nil
}

// CreateWish adds a wish to the child's wish list.
func (s *Service) CreateWish(ctx context.Context, p authz.Principal, child ids.UUID, in WishInput) (ids.UUID, error) {
	if err := p.Require(authz.ManageSavingsOwn, child); err != nil {
		return ids.UUID{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 60 || utf8.RuneCountInString(in.Description) > 500 {
		return ids.UUID{}, ErrInvalid
	}
	if in.Price != nil {
		if err := money.ValidateTransaction(*in.Price); err != nil {
			return ids.UUID{}, err
		}
	}
	link, err := CleanLink(in.Link)
	if err != nil {
		return ids.UUID{}, err
	}
	if in.Priority < 1 || in.Priority > 3 {
		in.Priority = 2
	}
	id := ids.New()
	var price *int64
	if in.Price != nil {
		v := int64(*in.Price)
		price = &v
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO wishes (id, family_id, child_id, name, price, description, link, priority, icon)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, p.FamilyID, child, in.Name, price, strings.TrimSpace(in.Description), link, in.Priority, validIcon(in.Icon))
	return id, err
}

// Wishes lists open wishes of a child, highest priority first.
func (s *Service) Wishes(ctx context.Context, p authz.Principal, child ids.UUID) ([]Wish, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT id, child_id, name, price, description, link, priority, icon, status, goal_id, created_at
		FROM wishes WHERE family_id = $1 AND child_id = $2 AND status = 'open' ORDER BY priority, created_at`, p.FamilyID, child)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Wish
	for rows.Next() {
		var w Wish
		var price *int64
		if err := rows.Scan(&w.ID, &w.ChildID, &w.Name, &price, &w.Description, &w.Link, &w.Priority, &w.Icon, &w.Status, &w.GoalID, &w.CreatedAt); err != nil {
			return nil, err
		}
		if price != nil {
			a := money.Amount(*price)
			w.Price = &a
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Service) wishChild(ctx context.Context, q db.Querier, p authz.Principal, wish ids.UUID) (ids.UUID, error) {
	var child ids.UUID
	err := q.QueryRow(ctx, `SELECT child_id FROM wishes WHERE family_id = $1 AND id = $2 AND status = 'open'`, p.FamilyID, wish).Scan(&child)
	if err != nil || !p.CanAccessChild(child) {
		return ids.UUID{}, db.ErrNotFound
	}
	return child, p.Require(authz.ManageSavingsOwn, child)
}

// ArchiveWish removes a wish from the open list.
func (s *Service) ArchiveWish(ctx context.Context, p authz.Principal, wish ids.UUID) error {
	if _, err := s.wishChild(ctx, s.Pool, p, wish); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE wishes SET status = 'archived' WHERE id = $1`, wish)
	return err
}

// ConvertWish turns a wish into a savings goal.
func (s *Service) ConvertWish(ctx context.Context, p authz.Principal, wish ids.UUID, target money.Amount) (ids.UUID, error) {
	child, err := s.wishChild(ctx, s.Pool, p, wish)
	if err != nil {
		return ids.UUID{}, err
	}
	var w Wish
	if err := s.Pool.QueryRow(ctx, `SELECT name, description, icon FROM wishes WHERE id = $1`, wish).Scan(&w.Name, &w.Description, &w.Icon); err != nil {
		return ids.UUID{}, err
	}
	goal, err := s.Create(ctx, p, child, GoalInput{Name: w.Name, Description: w.Description, Target: target, Icon: w.Icon, Priority: 100})
	if err != nil {
		return ids.UUID{}, err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE wishes SET status = 'converted', goal_id = $2 WHERE id = $1`, wish, goal)
	return goal, err
}
