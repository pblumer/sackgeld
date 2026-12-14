package allowance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	"github.com/pblumer/sackgeld/internal/savings"
)

// Errors.
var (
	ErrInvalid        = errors.New("invalid pocket money rule")
	ErrBacklogPending = errors.New("missed payments of this rule are still being processed")
	ErrEnded          = errors.New("pocket money rule has ended")
)

// Rule is a recurring pocket money rule.
type Rule struct {
	ID        ids.UUID
	ChildID   ids.UUID
	OwnerID   ids.UUID
	OwnerName string
	Name      string
	Amount    money.Amount
	Schedule  Schedule
	Timezone  string
	Paused    bool
	Ended     bool
	Version   int
	NextDate  *Date
	NextDueAt *time.Time
	CreatedAt time.Time
}

// Input defines a rule.
type Input struct {
	Name       string
	Amount     money.Amount
	Recurrence Recurrence
	Weekday    time.Weekday
	DayOfMonth int
	Start      Date
	End        *Date
	// Owner is the contributing parent; defaults to the acting parent.
	Owner ids.UUID
}

// Service manages rules and executes due occurrences.
type Service struct {
	Pool    *pgxpool.Pool
	Ledger  *ledger.Service
	Savings *savings.Service
	Clock   clock.Clock
	Log     *slog.Logger
}

func (in *Input) schedule() Schedule {
	s := Schedule{Recurrence: in.Recurrence, Start: in.Start, End: in.End}
	if in.Recurrence == Monthly {
		s.DayOfMonth = in.DayOfMonth
	} else {
		s.Weekday = in.Weekday
	}
	return s
}

func (in *Input) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 60 {
		return ErrInvalid
	}
	if in.Amount <= 0 || in.Amount > money.MaxAllowance {
		return money.ErrOutOfRange
	}
	return in.schedule().Validate()
}

const ruleSelect = `SELECT r.id, r.child_id, r.owner_id, u.display_name, r.name, r.amount, r.recurrence, r.weekday, r.day_of_month,
	r.start_date, r.end_date, r.timezone, r.paused, r.ended, r.version, r.next_date, r.next_due_at, r.created_at
	FROM allowance_rules r JOIN users u ON u.id = r.owner_id`

func scanRule(row pgx.Row) (Rule, error) {
	var r Rule
	var rec string
	var wd, dom *int
	err := row.Scan(&r.ID, &r.ChildID, &r.OwnerID, &r.OwnerName, &r.Name, &r.Amount, &rec, &wd, &dom,
		&r.Schedule.Start, &r.Schedule.End, &r.Timezone, &r.Paused, &r.Ended, &r.Version, &r.NextDate, &r.NextDueAt, &r.CreatedAt)
	if err != nil {
		return r, db.NotFound(err)
	}
	r.Schedule.Recurrence = Recurrence(rec)
	if wd != nil {
		r.Schedule.Weekday = time.Weekday(*wd)
	}
	if dom != nil {
		r.Schedule.DayOfMonth = *dom
	}
	return r, nil
}

func loc(tz string) *time.Location {
	l, err := time.LoadLocation(tz)
	if err != nil {
		l, _ = time.LoadLocation("Europe/Zurich")
	}
	return l
}

// nextFrom computes the next occurrence on or after max(from, start) and its due instant.
func nextFrom(s Schedule, from Date, tz string) (*Date, *time.Time) {
	d, ok := s.OnOrAfter(from)
	if !ok {
		return nil, nil
	}
	due := DueAt(d, loc(tz))
	return &d, &due
}

func (s *Service) today(tz string) Date { return ToDate(s.Clock.Now(), loc(tz)) }

func snapshot(ctx context.Context, tx pgx.Tx, rule ids.UUID, actor ids.UUID, change string) error {
	var snap []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) - 'next_due_at' - 'updated_at' FROM allowance_rules r WHERE id = $1`, rule).Scan(&snap); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO allowance_rule_versions (rule_id, version, snapshot, changed_by, change)
		SELECT id, version, $2, $3, $4 FROM allowance_rules WHERE id = $1`, rule, snap, actor, change)
	return err
}

func (s *Service) auditRule(ctx context.Context, tx pgx.Tx, p authz.Principal, action string, rule ids.UUID, details map[string]any) error {
	if err := snapshot(ctx, tx, rule, p.UserID, action); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
		Action: "allowance." + action, TargetType: "allowance_rule", TargetID: ids.String(rule), Details: details})
}

// Create adds a rule. Payments start at the first occurrence on or after
// max(start, today); no retroactive payments are created.
func (s *Service) Create(ctx context.Context, p authz.Principal, child ids.UUID, in Input) (ids.UUID, error) {
	if err := p.Require(authz.ManageAllowance, child); err != nil {
		return ids.UUID{}, err
	}
	if err := in.validate(); err != nil {
		return ids.UUID{}, err
	}
	if !in.Owner.Valid {
		in.Owner = p.UserID
	}
	id := ids.New()
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var tz string
		if err := tx.QueryRow(ctx, `SELECT timezone FROM families WHERE id = $1`, p.FamilyID).Scan(&tz); err != nil {
			return err
		}
		if err := s.checkOwner(ctx, tx, p, in.Owner, child); err != nil {
			return err
		}
		sch := in.schedule()
		from := Later(s.today(tz), sch.Start)
		nd, due := nextFrom(sch, from, tz)
		var wd, dom *int
		if sch.Recurrence == Monthly {
			dom = &sch.DayOfMonth
		} else {
			w := int(sch.Weekday)
			wd = &w
		}
		if _, err := tx.Exec(ctx, `INSERT INTO allowance_rules (id, family_id, child_id, owner_id, name, amount, recurrence, weekday, day_of_month,
			start_date, end_date, timezone, next_date, next_due_at, ended) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
			id, p.FamilyID, child, in.Owner, in.Name, int64(in.Amount), string(sch.Recurrence), wd, dom, sch.Start, sch.End, tz, nd, due, nd == nil); err != nil {
			return err
		}
		return s.auditRule(ctx, tx, p, "create", id, map[string]any{"amount": int64(in.Amount), "recurrence": string(sch.Recurrence)})
	})
	return id, err
}

func (s *Service) checkOwner(ctx context.Context, tx pgx.Tx, p authz.Principal, owner, child ids.UUID) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM child_access a JOIN users u ON u.id = a.parent_id
		WHERE a.child_id = $1 AND a.parent_id = $2 AND a.revoked_at IS NULL AND u.status = 'active' AND u.family_id = $3)`,
		child, owner, p.FamilyID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalid
	}
	return nil
}

func (s *Service) lock(ctx context.Context, tx pgx.Tx, p authz.Principal, id ids.UUID) (Rule, error) {
	r, err := scanRule(tx.QueryRow(ctx, ruleSelect+` WHERE r.family_id = $1 AND r.id = $2 FOR UPDATE OF r`, p.FamilyID, id))
	if err != nil {
		return r, err
	}
	if !p.CanAccessChild(r.ChildID) {
		return Rule{}, db.ErrNotFound
	}
	return r, p.Require(authz.ManageAllowance, r.ChildID)
}

func (s *Service) backlog(r Rule) bool {
	return !r.Paused && !r.Ended && r.NextDueAt != nil && !r.NextDueAt.After(s.Clock.Now())
}

// Update changes a rule. Changes apply to future occurrences only; already committed
// payments remain unchanged. Updates are refused while missed occurrences are pending.
func (s *Service) Update(ctx context.Context, p authz.Principal, id ids.UUID, in Input) error {
	if err := in.validate(); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if r.Ended {
			return ErrEnded
		}
		if s.backlog(r) {
			return ErrBacklogPending
		}
		if !in.Owner.Valid {
			in.Owner = r.OwnerID
		}
		if err := s.checkOwner(ctx, tx, p, in.Owner, r.ChildID); err != nil {
			return err
		}
		sch := in.schedule()
		// Never re-pay a date that was already executed.
		from := Later(s.today(r.Timezone), sch.Start)
		var last *Date
		if err := tx.QueryRow(ctx, `SELECT max(scheduled_date) FROM allowance_occurrences WHERE rule_id = $1 AND status = 'executed'`, id).Scan(&last); err != nil {
			return err
		}
		if last != nil && !from.After(*last) {
			from = last.AddDate(0, 0, 1)
		}
		nd, due := nextFrom(sch, from, r.Timezone)
		var wd, dom *int
		if sch.Recurrence == Monthly {
			dom = &sch.DayOfMonth
		} else {
			w := int(sch.Weekday)
			wd = &w
		}
		if _, err := tx.Exec(ctx, `UPDATE allowance_rules SET name=$2, amount=$3, recurrence=$4, weekday=$5, day_of_month=$6, start_date=$7,
			end_date=$8, owner_id=$9, next_date=$10, next_due_at=$11, ended=$12, version = version + 1, updated_at = now() WHERE id = $1`,
			id, in.Name, int64(in.Amount), string(sch.Recurrence), wd, dom, sch.Start, sch.End, in.Owner, nd, due, nd == nil); err != nil {
			return err
		}
		return s.auditRule(ctx, tx, p, "update", id, map[string]any{"amount": int64(in.Amount), "previous_amount": int64(r.Amount)})
	})
}

// SetPaused pauses or resumes a rule. Resuming continues with the next occurrence
// from today; the paused period is not paid retroactively.
func (s *Service) SetPaused(ctx context.Context, p authz.Principal, id ids.UUID, paused bool) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if r.Ended {
			return ErrEnded
		}
		if r.Paused == paused {
			return nil
		}
		if paused {
			if s.backlog(r) {
				return ErrBacklogPending
			}
			if _, err := tx.Exec(ctx, `UPDATE allowance_rules SET paused = true, version = version + 1, updated_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
			return s.auditRule(ctx, tx, p, "pause", id, nil)
		}
		from := Later(s.today(r.Timezone), r.Schedule.Start)
		if r.NextDate != nil && r.NextDate.After(from) {
			from = *r.NextDate
		}
		nd, due := nextFrom(r.Schedule, from, r.Timezone)
		if _, err := tx.Exec(ctx, `UPDATE allowance_rules SET paused = false, next_date = $2, next_due_at = $3, ended = $4,
			version = version + 1, updated_at = now() WHERE id = $1`, id, nd, due, nd == nil); err != nil {
			return err
		}
		return s.auditRule(ctx, tx, p, "resume", id, nil)
	})
}

// End permanently ends a rule.
func (s *Service) End(ctx context.Context, p authz.Principal, id ids.UUID) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := s.lock(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if r.Ended {
			return nil
		}
		if s.backlog(r) {
			return ErrBacklogPending
		}
		if _, err := tx.Exec(ctx, `UPDATE allowance_rules SET ended = true, next_date = NULL, next_due_at = NULL,
			version = version + 1, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return s.auditRule(ctx, tx, p, "end", id, nil)
	})
}

// List returns the child's rules.
func (s *Service) List(ctx context.Context, p authz.Principal, child ids.UUID) ([]Rule, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, ruleSelect+` WHERE r.family_id = $1 AND r.child_id = $2 ORDER BY r.ended, r.created_at`, p.FamilyID, child)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Get returns one rule.
func (s *Service) Get(ctx context.Context, p authz.Principal, id ids.UUID) (Rule, error) {
	r, err := scanRule(s.Pool.QueryRow(ctx, ruleSelect+` WHERE r.family_id = $1 AND r.id = $2`, p.FamilyID, id))
	if err != nil {
		return r, err
	}
	if !p.CanAccessChild(r.ChildID) {
		return Rule{}, db.ErrNotFound
	}
	return r, nil
}

// Version is one entry of a rule's change history.
type Version struct {
	Version   int
	Change    string
	ActorName string
	Amount    money.Amount
	CreatedAt time.Time
}

// History returns the rule's change history, newest first.
func (s *Service) History(ctx context.Context, p authz.Principal, id ids.UUID) ([]Version, error) {
	if _, err := s.Get(ctx, p, id); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT v.version, v.change, coalesce(u.display_name, ''), (v.snapshot->>'amount')::bigint, v.created_at
		FROM allowance_rule_versions v LEFT JOIN users u ON u.id = v.changed_by WHERE v.rule_id = $1 ORDER BY v.version DESC, v.created_at DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Version
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.Version, &v.Change, &v.ActorName, &v.Amount, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// NextPayment is the next expected pocket money payment of a child.
type NextPayment struct {
	Date   Date
	Amount money.Amount
	Rules  int
}

// Next returns the next payment date and the total amount due on that date.
func (s *Service) Next(ctx context.Context, p authz.Principal, child ids.UUID) (*NextPayment, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return nil, err
	}
	var n NextPayment
	var d *Date
	err := s.Pool.QueryRow(ctx, `SELECT min(next_date), coalesce(sum(amount) FILTER (WHERE next_date = (SELECT min(next_date) FROM allowance_rules
			WHERE family_id = $1 AND child_id = $2 AND NOT paused AND NOT ended)), 0),
		count(*) FILTER (WHERE next_date = (SELECT min(next_date) FROM allowance_rules WHERE family_id = $1 AND child_id = $2 AND NOT paused AND NOT ended))
		FROM allowance_rules WHERE family_id = $1 AND child_id = $2 AND NOT paused AND NOT ended`, p.FamilyID, child).Scan(&d, &n.Amount, &n.Rules)
	if err != nil || d == nil {
		return nil, err
	}
	n.Date = *d
	return &n, nil
}

// ---------------------------------------------------------------------------
// Scheduler
// ---------------------------------------------------------------------------

// ProcessDue executes due occurrences, one occurrence per database transaction,
// until no due work remains or limit occurrences were processed. Multiple
// instances may run concurrently: rows are claimed with FOR UPDATE SKIP LOCKED,
// occurrences are unique per (rule, date) and ledger postings are idempotent.
func (s *Service) ProcessDue(ctx context.Context, limit int) (int, error) {
	n := 0
	for n < limit {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		did, err := s.processOne(ctx)
		if err != nil {
			return n, err
		}
		if !did {
			return n, nil
		}
		n++
	}
	return n, nil
}

type claimed struct {
	id, family, child, owner ids.UUID
	name                     string
	amount                   money.Amount
	date                     Date
	tz                       string
	sch                      Schedule
}

func (s *Service) processOne(ctx context.Context) (bool, error) {
	var c claimed
	var found bool
	var execErr error
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		found = false
		r, err := scanRule(tx.QueryRow(ctx, ruleSelect+` WHERE NOT r.paused AND NOT r.ended AND r.next_due_at <= $1
			ORDER BY r.next_due_at, r.id LIMIT 1 FOR UPDATE OF r SKIP LOCKED`, s.Clock.Now()))
		if errors.Is(err, db.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		var family ids.UUID
		if err := tx.QueryRow(ctx, `SELECT family_id FROM allowance_rules WHERE id = $1`, r.ID).Scan(&family); err != nil {
			return err
		}
		c = claimed{id: r.ID, family: family, child: r.ChildID, owner: r.OwnerID, name: r.Name, amount: r.Amount,
			date: *r.NextDate, tz: r.Timezone, sch: r.Schedule}
		// Execute the occurrence in a savepoint so that a failure can be recorded
		// while still advancing nothing (the occurrence is retried later).
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		if execErr = s.execute(ctx, sp, c); execErr != nil {
			_ = sp.Rollback(ctx)
			return s.recordFailure(ctx, tx, c, execErr)
		}
		if err := sp.Commit(ctx); err != nil {
			return err
		}
		nd, due := nextFrom(c.sch, c.date.AddDate(0, 0, 1), c.tz)
		_, err = tx.Exec(ctx, `UPDATE allowance_rules SET next_date = $2, next_due_at = $3, ended = $4 WHERE id = $1`, c.id, nd, due, nd == nil)
		return err
	})
	if err != nil {
		return false, err
	}
	if execErr != nil {
		if s.Log != nil {
			s.Log.Error("pocket money occurrence failed", "rule", ids.String(c.id), "date", c.date.Format("2006-01-02"), "error", execErr)
		}
	}
	return found, nil
}

func (s *Service) execute(ctx context.Context, tx pgx.Tx, c claimed) error {
	occ := ids.New()
	var existing ids.UUID
	var status string
	err := tx.QueryRow(ctx, `SELECT id, status FROM allowance_occurrences WHERE rule_id = $1 AND scheduled_date = $2`, c.id, c.date).Scan(&existing, &status)
	switch {
	case err == nil && status == "executed":
		// Already executed (e.g. state restored from an older backup of the rule row): never pay twice.
		return nil
	case err == nil:
		occ = existing
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	pocket, err := ledger.ChildAccount(ctx, tx, c.family, c.child, ledger.Pocket)
	if err != nil {
		return err
	}
	ext, err := ledger.SystemAccount(ctx, tx, c.family, ledger.External)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("allowance:%s:%s", ids.String(c.id), c.date.Format("2006-01-02"))
	if _, err := tx.Exec(ctx, `INSERT INTO allowance_occurrences (id, rule_id, family_id, scheduled_date, status)
		VALUES ($1, $2, $3, $4, 'failed') ON CONFLICT (rule_id, scheduled_date) DO NOTHING`, occ, c.id, c.family, c.date); err != nil {
		return err
	}
	t, _, err := s.Ledger.Post(ctx, tx, ledger.PostRequest{FamilyID: c.family, ChildID: c.child, Type: ledger.Allowance,
		Amount: c.amount, Source: ext, Dest: pocket, EffectiveDate: c.date, Actor: ledger.Actor{System: true, UserID: c.owner},
		Description: c.name, OccurrenceID: occ, IdempotencyKey: key})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE allowance_occurrences SET status = 'executed', transaction_id = $2, last_error = NULL, updated_at = now() WHERE id = $1`, occ, t.ID); err != nil {
		return err
	}
	saved, err := s.Savings.ApplyAutoSavings(ctx, tx, c.family, c.child, c.id, c.amount, c.date, key)
	if err != nil {
		return err
	}
	var savedSum money.Amount
	for _, x := range saved {
		savedSum += x.Amount
	}
	if err := audit.Record(ctx, tx, audit.Event{FamilyID: c.family, ActorID: c.owner, ActorRole: "system",
		Action: "ledger.allowance", TargetType: "transaction", TargetID: ids.String(t.ID),
		Details: map[string]any{"amount": int64(c.amount), "rule": ids.String(c.id), "date": c.date.Format("2006-01-02")}}); err != nil {
		return err
	}
	return notifications.Enqueue(ctx, tx, notifications.Event{Kind: notifications.AllowanceCredited, FamilyID: c.family,
		ChildID: ids.String(c.child), Audience: "child", Link: "/tx/" + ids.String(t.ID),
		Params: map[string]any{"amount": int64(c.amount), "description": c.name, "saved": int64(savedSum)}})
}

func (s *Service) recordFailure(ctx context.Context, tx pgx.Tx, c claimed, cause error) error {
	var attempts int
	msg := cause.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	err := tx.QueryRow(ctx, `INSERT INTO allowance_occurrences (id, rule_id, family_id, scheduled_date, status, last_error)
		VALUES ($1, $2, $3, $4, 'failed', $5)
		ON CONFLICT (rule_id, scheduled_date) DO UPDATE SET attempts = allowance_occurrences.attempts + 1, last_error = $5, updated_at = now()
		RETURNING attempts`, ids.New(), c.id, c.family, c.date, msg).Scan(&attempts)
	if err != nil {
		return err
	}
	// Bounded exponential backoff; the occurrence is never skipped.
	backoff := time.Duration(min(1<<min(attempts, 10), 360)) * time.Minute
	if _, err := tx.Exec(ctx, `UPDATE allowance_rules SET next_due_at = $2 WHERE id = $1`, c.id, s.Clock.Now().Add(backoff)); err != nil {
		return err
	}
	if attempts == 3 {
		return notifications.Enqueue(ctx, tx, notifications.Event{Kind: notifications.AllowanceFailed, FamilyID: c.family,
			ChildID: ids.String(c.child), Audience: "parents", Params: map[string]any{"description": c.name}})
	}
	return nil
}

// Health reports scheduler state for operations.
type Health struct {
	Overdue       int
	FailedPending int
	OldestOverdue *time.Time
}

// Health returns the number of overdue rules and failed occurrences.
func (s *Service) Health(ctx context.Context) (Health, error) {
	var h Health
	err := s.Pool.QueryRow(ctx, `SELECT count(*), min(next_due_at) FROM allowance_rules
		WHERE NOT paused AND NOT ended AND next_due_at <= $1`, s.Clock.Now().Add(-10*time.Minute)).Scan(&h.Overdue, &h.OldestOverdue)
	if err != nil {
		return h, err
	}
	err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM allowance_occurrences WHERE status = 'failed'`).Scan(&h.FailedPending)
	return h, err
}
