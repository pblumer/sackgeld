// Package exports provides user data exports: CSV transactions and a
// machine-readable JSON export of all family data the principal may access.
package exports

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Service writes exports.
type Service struct {
	Pool *pgxpool.Pool
}

// csvSafe prevents spreadsheet formula injection.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func amount(a int64) string { return money.FormatInput(money.Amount(a)) }

func signed(a int64) string {
	if a < 0 {
		return "-" + amount(-a)
	}
	return amount(a)
}

func (s *Service) children(p authz.Principal, child ids.UUID) ([]ids.UUID, error) {
	if child.Valid {
		if err := p.Require(authz.ExportData, child); err != nil {
			return nil, err
		}
		return []ids.UUID{child}, nil
	}
	return p.Children, nil
}

func (s *Service) audit(ctx context.Context, p authz.Principal, kind string) {
	_ = audit.Record(ctx, s.Pool, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
		Action: "export." + kind, TargetType: "family", TargetID: ids.String(p.FamilyID)})
}

// CSV writes all transactions of the given child (or all accessible children).
// The amount column is the signed effect on the child's total wealth.
func (s *Service) CSV(ctx context.Context, p authz.Principal, child ids.UUID, w io.Writer) error {
	children, err := s.children(p, child)
	if err != nil {
		return err
	}
	rows, err := s.Pool.Query(ctx, `SELECT t.id, t.effective_date, t.created_at, c.display_name, t.type, t.classification,
		t.description, coalesce(cat.name, cat.builtin_key, ''), t.amount,
		coalesce((SELECT sum(p.amount) FROM ledger_postings p JOIN accounts a ON a.id = p.account_id
		          WHERE p.transaction_id = t.id AND a.child_id = t.child_id), 0),
		sa.kind, da.kind, coalesce(u.display_name, ''), t.origin, t.entered_by_child, coalesce(t.original_id::text, ''), t.currency, t.notes
		FROM ledger_transactions t JOIN users c ON c.id = t.child_id
		JOIN accounts sa ON sa.id = t.source_account_id JOIN accounts da ON da.id = t.dest_account_id
		LEFT JOIN categories cat ON cat.id = t.category_id LEFT JOIN users u ON u.id = t.actor_id
		WHERE t.family_id = $1 AND t.child_id = ANY($2) ORDER BY t.effective_date, t.created_at`, p.FamilyID, children)
	if err != nil {
		return err
	}
	defer rows.Close()
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "date", "recorded_at", "child", "type", "classification", "description", "category",
		"amount", "wealth_effect", "from_account", "to_account", "actor", "origin", "entered_by_child", "original_id", "currency", "notes"})
	for rows.Next() {
		var id ids.UUID
		var date, created time.Time
		var childName, typ, class, desc, cat, sk, dk, actor, origin, orig, cur, notes string
		var amt, delta int64
		var byChild bool
		if err := rows.Scan(&id, &date, &created, &childName, &typ, &class, &desc, &cat, &amt, &delta, &sk, &dk, &actor, &origin, &byChild, &orig, &cur, &notes); err != nil {
			return err
		}
		if err := cw.Write([]string{ids.String(id), date.Format("2006-01-02"), created.UTC().Format(time.RFC3339), csvSafe(childName), typ, class,
			csvSafe(desc), csvSafe(cat), amount(amt), signed(delta), sk, dk, csvSafe(actor), origin, boolStr(byChild), orig, strings.TrimSpace(cur), csvSafe(notes)}); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	s.audit(ctx, p, "csv")
	return cw.Error()
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// queryJSON returns rows of a query as a JSON array using PostgreSQL's json aggregation.
func queryJSON(ctx context.Context, q pgx.Tx, sql string, args ...any) (json.RawMessage, error) {
	var b []byte
	err := q.QueryRow(ctx, `SELECT coalesce(json_agg(x), '[]'::json) FROM (`+sql+`) x`, args...).Scan(&b)
	return b, err
}

// JSON writes a machine-readable export. Parents export the family with all children
// assigned to them; children export their own data. Secrets (credentials, session
// and recovery hashes, push keys) are never included.
func (s *Service) JSON(ctx context.Context, p authz.Principal, w io.Writer) error {
	children := p.Children
	out := map[string]any{
		"format":      "sackgeld-export",
		"version":     1,
		"exported_at": time.Now().UTC().Format(time.RFC3339),
		"currency":    "CHF",
		"note":        "Amounts are integer minor units (Rappen).",
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY`); err != nil {
		return err
	}
	parts := []struct {
		key, sql string
	}{
		{"family", `SELECT id, name, currency, timezone, locale, created_at FROM families WHERE id = $1 AND cardinality($2::uuid[]) >= 0`},
		{"members", `SELECT id, role, display_name, avatar, locale, status, created_at FROM users WHERE family_id = $1 AND (role = 'parent' OR id = ANY($2))`},
		{"child_access", `SELECT child_id, parent_id, granted_at, revoked_at FROM child_access WHERE family_id = $1 AND child_id = ANY($2)`},
		{"accounts", `SELECT id, child_id, kind, savings_goal_id, currency, balance FROM accounts WHERE family_id = $1 AND child_id = ANY($2)`},
		{"transactions", `SELECT t.id, t.child_id, t.type, t.classification, t.currency, t.amount, t.effective_date, t.created_at, t.actor_id,
			t.origin, t.entered_by_child, t.description, t.notes, t.category_id, t.source_account_id, t.dest_account_id, t.savings_goal_id,
			t.request_id, t.original_id, (SELECT json_agg(json_build_object('account_id', p.account_id, 'amount', p.amount)) FROM ledger_postings p WHERE p.transaction_id = t.id) AS postings
			FROM ledger_transactions t WHERE t.family_id = $1 AND t.child_id = ANY($2) ORDER BY t.effective_date, t.created_at`},
		{"categories", `SELECT id, builtin_key, name, icon, archived_at FROM categories WHERE family_id = $1 AND cardinality($2::uuid[]) >= 0`},
		{"savings_goals", `SELECT id, child_id, name, description, target_amount, target_date, icon, priority, state, created_at, achieved_at, closed_at FROM savings_goals WHERE family_id = $1 AND child_id = ANY($2)`},
		{"savings_allocation_rules", `SELECT id, child_id, goal_id, allowance_rule_id, kind, value, priority, active FROM savings_allocation_rules WHERE family_id = $1 AND child_id = ANY($2)`},
		{"allowance_rules", `SELECT id, child_id, owner_id, name, amount, currency, recurrence, weekday, day_of_month, start_date, end_date, timezone, paused, ended, version, next_date FROM allowance_rules WHERE family_id = $1 AND child_id = ANY($2)`},
		{"allowance_occurrences", `SELECT o.rule_id, o.scheduled_date, o.status, o.transaction_id FROM allowance_occurrences o JOIN allowance_rules r ON r.id = o.rule_id WHERE r.family_id = $1 AND r.child_id = ANY($2)`},
		{"payment_requests", `SELECT id, child_id, kind, amount, description, notes, category_id, savings_goal_id, status, decided_by, decided_at, executed_at, transaction_id, expires_at, created_at FROM payment_requests WHERE family_id = $1 AND child_id = ANY($2)`},
		{"wishes", `SELECT id, child_id, name, price, description, link, priority, status, goal_id, created_at FROM wishes WHERE family_id = $1 AND child_id = ANY($2)`},
		{"attachments", `SELECT id, child_id, target_kind, target_id, content_type, size_bytes, created_at FROM attachments WHERE family_id = $1 AND child_id = ANY($2)`},
	}
	for _, part := range parts {
		v, err := queryJSON(ctx, tx, part.sql, p.FamilyID, children)
		if err != nil {
			return err
		}
		out[part.key] = v
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	_ = tx.Commit(ctx)
	s.audit(ctx, p, "json")
	return nil
}
