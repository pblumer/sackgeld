package ledger

import (
	"context"
	"fmt"

	"github.com/pblumer/sackgeld/internal/platform/db"
)

// Finding is one ledger integrity problem.
type Finding struct {
	Check  string
	Detail string
}

// check is a read-only SQL query returning one text column per problem.
type check struct {
	name  string
	query string
}

var checks = []check{
	{"unbalanced_transactions", `SELECT t.id::text || ' sum=' || coalesce(sum(p.amount),0) || ' postings=' || count(p.id)
		FROM ledger_transactions t LEFT JOIN ledger_postings p ON p.transaction_id = t.id
		GROUP BY t.id HAVING coalesce(sum(p.amount),0) <> 0 OR count(p.id) < 2`},
	{"orphaned_postings", `SELECT p.id::text FROM ledger_postings p
		LEFT JOIN ledger_transactions t ON t.id = p.transaction_id WHERE t.id IS NULL`},
	{"invalid_account_references", `SELECT t.id::text FROM ledger_transactions t
		WHERE NOT EXISTS (SELECT 1 FROM ledger_postings p WHERE p.transaction_id = t.id AND p.account_id = t.source_account_id AND p.amount = -t.amount)
		   OR NOT EXISTS (SELECT 1 FROM ledger_postings p WHERE p.transaction_id = t.id AND p.account_id = t.dest_account_id AND p.amount = t.amount)`},
	{"cross_family_postings", `SELECT p.id::text FROM ledger_postings p
		JOIN ledger_transactions t ON t.id = p.transaction_id JOIN accounts a ON a.id = p.account_id
		WHERE p.family_id <> t.family_id OR a.family_id <> t.family_id`},
	{"cross_child_postings", `SELECT p.id::text FROM ledger_postings p
		JOIN ledger_transactions t ON t.id = p.transaction_id JOIN accounts a ON a.id = p.account_id
		WHERE a.child_id IS NOT NULL AND a.child_id <> t.child_id`},
	{"currency_mismatch", `SELECT p.id::text FROM ledger_postings p
		JOIN ledger_transactions t ON t.id = p.transaction_id JOIN accounts a ON a.id = p.account_id
		WHERE p.currency <> t.currency OR a.currency <> t.currency`},
	{"negative_asset_balances", `SELECT a.id::text || ' balance=' || sum(p.amount) FROM accounts a
		JOIN ledger_postings p ON p.account_id = a.id
		WHERE a.kind IN ('pocket','cash','savings') GROUP BY a.id HAVING sum(p.amount) < 0`},
	{"balance_projection_mismatch", `SELECT a.id::text || ' projected=' || a.balance || ' ledger=' || coalesce(s.total, 0)
		FROM accounts a LEFT JOIN (SELECT account_id, sum(amount) AS total FROM ledger_postings GROUP BY account_id) s
		ON s.account_id = a.id WHERE a.balance <> coalesce(s.total, 0)`},
	{"duplicate_allowance_occurrences", `SELECT allowance_occurrence_id::text FROM ledger_transactions
		WHERE type = 'allowance' AND allowance_occurrence_id IS NOT NULL
		GROUP BY allowance_occurrence_id HAVING count(*) > 1`},
	{"allowance_occurrence_mismatch", `SELECT o.id::text FROM allowance_occurrences o
		WHERE o.status = 'executed' AND NOT EXISTS (SELECT 1 FROM ledger_transactions t WHERE t.id = o.transaction_id AND t.type = 'allowance')`},
	{"invalid_reversals", `SELECT r.id::text FROM ledger_transactions r JOIN ledger_transactions o ON o.id = r.original_id
		WHERE r.type = 'reversal' AND (o.type = 'reversal' OR r.amount <> o.amount
		  OR r.source_account_id <> o.dest_account_id OR r.dest_account_id <> o.source_account_id
		  OR r.classification <> o.classification OR r.family_id <> o.family_id)`},
	{"excessive_refunds", `SELECT o.id::text || ' refunded=' || sum(r.amount) FROM ledger_transactions o
		JOIN ledger_transactions r ON r.original_id = o.id AND r.type = 'refund'
		WHERE NOT EXISTS (SELECT 1 FROM ledger_transactions v WHERE v.original_id = r.id AND v.type = 'reversal')
		GROUP BY o.id, o.amount HAVING sum(r.amount) > o.amount`},
	{"invalid_reservations", `SELECT r.id::text FROM reservations r JOIN payment_requests q ON q.id = r.request_id
		WHERE (r.status = 'active' AND q.status <> 'approved') OR (q.status = 'approved' AND r.status <> 'active')`},
	{"over_reserved_accounts", `SELECT a.id::text FROM accounts a JOIN reservations r ON r.account_id = a.id AND r.status = 'active'
		GROUP BY a.id, a.balance HAVING sum(r.amount) > a.balance`},
}

// Verify runs all read-only integrity checks. It never modifies data.
func Verify(ctx context.Context, q db.Querier) ([]Finding, error) {
	var out []Finding
	for _, c := range checks {
		rows, err := q.Query(ctx, c.query)
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", c.name, err)
		}
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, Finding{Check: c.name, Detail: d})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CheckNames lists the verification checks.
func CheckNames() []string {
	out := make([]string, len(checks))
	for i, c := range checks {
		out[i] = c.name
	}
	return out
}
