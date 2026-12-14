package identity

import (
	"context"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// LoadPrincipal loads an active user's authorization context from the database.
// Parents get their currently assigned (non-revoked) children of active status;
// children get themselves. Deactivated users yield db.ErrNotFound.
func LoadPrincipal(ctx context.Context, q db.Querier, user ids.UUID) (authz.Principal, error) {
	var p authz.Principal
	var role string
	err := q.QueryRow(ctx, `SELECT u.id, u.family_id, u.role, u.display_name, u.locale, u.theme,
		CASE WHEN u.role = 'child' THEN ARRAY[u.id]
		     ELSE coalesce((SELECT array_agg(a.child_id ORDER BY c.created_at) FROM child_access a JOIN users c ON c.id = a.child_id
		                    WHERE a.parent_id = u.id AND a.revoked_at IS NULL AND c.status = 'active'), '{}') END
		FROM users u WHERE u.id = $1 AND u.status = 'active'`, user).
		Scan(&p.UserID, &p.FamilyID, &role, &p.DisplayName, &p.Locale, &p.Theme, &p.Children)
	if err != nil {
		return authz.Principal{}, db.NotFound(err)
	}
	p.Role = authz.Role(role)
	return p, nil
}
