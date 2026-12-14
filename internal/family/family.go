// Package family manages families, memberships, child profiles and parent access assignments.
package family

import (
	"context"
	"crypto/rand"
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
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Errors.
var (
	ErrInvalidName  = errors.New("invalid name")
	ErrLastParent   = errors.New("the last active parent cannot be removed")
	ErrSelf         = errors.New("you cannot deactivate yourself")
	ErrConfirmation = errors.New("confirmation does not match the family name")
)

// Avatars selectable for profiles.
var Avatars = []string{"coin", "star", "rocket", "leaf", "wave", "mountain", "planet", "bolt", "heart", "paw"}

// Family is a household using Sackgeld.
type Family struct {
	ID        ids.UUID
	Name      string
	Currency  string
	Timezone  string
	Locale    string
	IsDemo    bool
	CreatedAt time.Time
}

// Member is a parent or child of a family.
type Member struct {
	ID          ids.UUID
	Role        authz.Role
	DisplayName string
	Avatar      string
	Locale      string
	Theme       string
	Status      string
	CreatedAt   time.Time
	// For children: parents with access. For parents: managed children.
	Access []ids.UUID
}

// Active reports whether the member is active.
func (m Member) Active() bool { return m.Status == "active" }

// Service manages families.
type Service struct {
	Pool *pgxpool.Pool
}

// CleanName validates a display or family name.
func CleanName(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > max {
		return "", ErrInvalidName
	}
	return s, nil
}

func validAvatar(a string) string {
	for _, x := range Avatars {
		if x == a {
			return a
		}
	}
	return "coin"
}

// CreateFamily creates a family with its system accounts, default categories and
// the first parent. It runs inside the caller's transaction (setup flow).
func CreateFamily(ctx context.Context, tx pgx.Tx, name, parentName, locale string, demo bool) (familyID, parentID ids.UUID, err error) {
	return CreateFamilyWithParent(ctx, tx, name, parentName, locale, demo, ids.New(), nil)
}

// CreateFamilyWithParent is CreateFamily with a predetermined parent id and WebAuthn
// user handle (used when the parent's passkey was registered before the family existed).
func CreateFamilyWithParent(ctx context.Context, tx pgx.Tx, name, parentName, locale string, demo bool, parent ids.UUID, handle []byte) (familyID, parentID ids.UUID, err error) {
	if name, err = CleanName(name, 80); err != nil {
		return
	}
	if parentName, err = CleanName(parentName, 60); err != nil {
		return
	}
	if locale != "en" {
		locale = "de-CH"
	}
	familyID, parentID = ids.New(), parent
	if _, err = tx.Exec(ctx, `INSERT INTO families (id, name, locale, is_demo) VALUES ($1, $2, $3, $4)`, familyID, name, locale, demo); err != nil {
		return
	}
	if err = ledger.CreateFamilyAccounts(ctx, tx, familyID); err != nil {
		return
	}
	if err = categories.Seed(ctx, tx, familyID); err != nil {
		return
	}
	if err = InsertUserWithHandle(ctx, tx, familyID, parentID, authz.Parent, parentName, locale, "coin", handle); err != nil {
		return
	}
	err = audit.Record(ctx, tx, audit.Event{FamilyID: familyID, ActorID: parentID, ActorRole: "parent",
		Action: "family.create", TargetType: "family", TargetID: ids.String(familyID)})
	return
}

// InsertUser inserts a user row with a random WebAuthn user handle.
func InsertUser(ctx context.Context, q db.Querier, family, id ids.UUID, role authz.Role, name, locale, avatar string) error {
	return InsertUserWithHandle(ctx, q, family, id, role, name, locale, avatar, nil)
}

// NewHandle returns a random 32 byte WebAuthn user handle.
func NewHandle() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// InsertUserWithHandle inserts a user with the given (or a new random) WebAuthn user handle.
func InsertUserWithHandle(ctx context.Context, q db.Querier, family, id ids.UUID, role authz.Role, name, locale, avatar string, handle []byte) error {
	if len(handle) == 0 {
		handle = NewHandle()
	}
	_, err := q.Exec(ctx, `INSERT INTO users (id, family_id, role, display_name, webauthn_handle, locale, avatar)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, family, string(role), name, handle, locale, validAvatar(avatar))
	return err
}

// Get returns the principal's family.
func (s *Service) Get(ctx context.Context, p authz.Principal) (Family, error) {
	var f Family
	err := s.Pool.QueryRow(ctx, `SELECT id, name, currency, timezone, locale, is_demo, created_at FROM families WHERE id = $1`, p.FamilyID).
		Scan(&f.ID, &f.Name, &f.Currency, &f.Timezone, &f.Locale, &f.IsDemo, &f.CreatedAt)
	return f, db.NotFound(err)
}

// Rename changes the family name (parents only).
func (s *Service) Rename(ctx context.Context, p authz.Principal, name string) error {
	if err := p.RequireParent(); err != nil {
		return err
	}
	name, err := CleanName(name, 80)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE families SET name = $2 WHERE id = $1`, p.FamilyID, name); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: "parent",
			Action: "family.rename", TargetType: "family", TargetID: ids.String(p.FamilyID)})
	})
}

// AddChild creates a child profile with its accounts. The creating parent is
// granted access; grantAll also grants access to all other active parents.
func (s *Service) AddChild(ctx context.Context, p authz.Principal, name, avatar string, grantAll bool) (ids.UUID, error) {
	if err := p.RequireParent(); err != nil {
		return ids.UUID{}, err
	}
	name, err := CleanName(name, 60)
	if err != nil {
		return ids.UUID{}, err
	}
	child := ids.New()
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var locale string
		if err := tx.QueryRow(ctx, `SELECT locale FROM families WHERE id = $1`, p.FamilyID).Scan(&locale); err != nil {
			return err
		}
		if err := InsertUser(ctx, tx, p.FamilyID, child, authz.Child, name, locale, avatar); err != nil {
			return err
		}
		if err := ledger.CreateChildAccounts(ctx, tx, p.FamilyID, child); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO child_access (family_id, child_id, parent_id, granted_by)
			SELECT $1, $2, id, $3 FROM users WHERE family_id = $1 AND role = 'parent' AND status = 'active' AND (id = $3 OR $4)`,
			p.FamilyID, child, p.UserID, grantAll); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: "parent",
			Action: "child.create", TargetType: "user", TargetID: ids.String(child)})
	})
	return child, err
}

// Members lists all family members visible to the principal. Parents see all
// parents and their assigned children; children see parents and themselves.
func (s *Service) Members(ctx context.Context, p authz.Principal) ([]Member, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id, u.role, u.display_name, u.avatar, u.locale, u.theme, u.status, u.created_at,
		coalesce(CASE WHEN u.role = 'child'
			THEN (SELECT array_agg(parent_id) FROM child_access WHERE child_id = u.id AND revoked_at IS NULL)
			ELSE (SELECT array_agg(child_id) FROM child_access WHERE parent_id = u.id AND revoked_at IS NULL) END, '{}')
		FROM users u WHERE u.family_id = $1 AND (u.role = 'parent' OR u.id = ANY($2))
		ORDER BY u.role DESC, u.created_at`, p.FamilyID, p.Children)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		var role string
		if err := rows.Scan(&m.ID, &role, &m.DisplayName, &m.Avatar, &m.Locale, &m.Theme, &m.Status, &m.CreatedAt, &m.Access); err != nil {
			return nil, err
		}
		m.Role = authz.Role(role)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Children returns the active children the principal can access, in creation order.
func (s *Service) Children(ctx context.Context, p authz.Principal) ([]Member, error) {
	ms, err := s.Members(ctx, p)
	if err != nil {
		return nil, err
	}
	var out []Member
	for _, m := range ms {
		if m.Role == authz.Child && p.CanAccessChild(m.ID) {
			out = append(out, m)
		}
	}
	return out, nil
}

// Member returns one visible member.
func (s *Service) Member(ctx context.Context, p authz.Principal, id ids.UUID) (Member, error) {
	ms, err := s.Members(ctx, p)
	if err != nil {
		return Member{}, err
	}
	for _, m := range ms {
		if m.ID == id {
			return m, nil
		}
	}
	return Member{}, db.ErrNotFound
}

// SetAccess grants or revokes a parent's access to a child. The last parent with
// access to a child cannot lose it.
func (s *Service) SetAccess(ctx context.Context, p authz.Principal, child, parent ids.UUID, grant bool) error {
	if err := p.RequireParentOf(child); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// Lock the child row to serialise concurrent access changes.
		var role string
		if err := tx.QueryRow(ctx, `SELECT role FROM users WHERE family_id = $1 AND id = $2 FOR UPDATE`, p.FamilyID, child).Scan(&role); err != nil || role != "child" {
			return db.ErrNotFound
		}
		var prole, pstatus string
		if err := tx.QueryRow(ctx, `SELECT role, status FROM users WHERE family_id = $1 AND id = $2`, p.FamilyID, parent).Scan(&prole, &pstatus); err != nil || prole != "parent" {
			return db.ErrNotFound
		}
		if grant {
			if pstatus != "active" {
				return db.ErrNotFound
			}
			if _, err := tx.Exec(ctx, `INSERT INTO child_access (family_id, child_id, parent_id, granted_by) VALUES ($1, $2, $3, $4)
				ON CONFLICT (child_id, parent_id) DO UPDATE SET revoked_at = NULL, granted_by = $4, granted_at = now()`,
				p.FamilyID, child, parent, p.UserID); err != nil {
				return err
			}
		} else {
			var others int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM child_access a JOIN users u ON u.id = a.parent_id
				WHERE a.child_id = $1 AND a.parent_id <> $2 AND a.revoked_at IS NULL AND u.status = 'active'`, child, parent).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				return ErrLastParent
			}
			if _, err := tx.Exec(ctx, `UPDATE child_access SET revoked_at = now() WHERE child_id = $1 AND parent_id = $2 AND revoked_at IS NULL`, child, parent); err != nil {
				return err
			}
		}
		action := "child_access.revoke"
		if grant {
			action = "child_access.grant"
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: "parent",
			Action: action, TargetType: "user", TargetID: ids.String(child), Details: map[string]any{"parent": ids.String(parent)}})
	})
}

// lockFamily serialises membership changes within a family.
func lockFamily(ctx context.Context, tx pgx.Tx, family ids.UUID) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM families WHERE id = $1 FOR UPDATE`, family)
	return err
}

// SetStatus deactivates or reactivates a member. Deactivation revokes all sessions
// and devices. The final active parent of the family, or the only active parent
// of any child, cannot be deactivated.
func (s *Service) SetStatus(ctx context.Context, p authz.Principal, member ids.UUID, active bool) error {
	if err := p.RequireParent(); err != nil {
		return err
	}
	if !active && member == p.UserID {
		return ErrSelf
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockFamily(ctx, tx, p.FamilyID); err != nil {
			return err
		}
		var role string
		if err := tx.QueryRow(ctx, `SELECT role FROM users WHERE family_id = $1 AND id = $2`, p.FamilyID, member).Scan(&role); err != nil {
			return db.NotFound(err)
		}
		if role == "child" && !p.CanAccessChild(member) {
			return authz.ErrForbidden
		}
		if !active && role == "parent" {
			var orphaned int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM child_access a WHERE a.parent_id = $1 AND a.revoked_at IS NULL
				AND NOT EXISTS (SELECT 1 FROM child_access b JOIN users u ON u.id = b.parent_id
					WHERE b.child_id = a.child_id AND b.parent_id <> $1 AND b.revoked_at IS NULL AND u.status = 'active')`, member).Scan(&orphaned); err != nil {
				return err
			}
			var otherParents int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE family_id = $1 AND role = 'parent' AND status = 'active' AND id <> $2`,
				p.FamilyID, member).Scan(&otherParents); err != nil {
				return err
			}
			if orphaned > 0 || otherParents == 0 {
				return ErrLastParent
			}
		}
		status := "active"
		if !active {
			status = "deactivated"
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET status = $3 WHERE family_id = $1 AND id = $2`, p.FamilyID, member, status); err != nil {
			return err
		}
		if !active {
			if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, member); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE devices SET revoked_at = now(), revoked_by = $2 WHERE user_id = $1 AND revoked_at IS NULL`, member, p.UserID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1`, member); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: "parent",
			Action: "member." + status, TargetType: "user", TargetID: ids.String(member)})
	})
}

// UpdateProfile changes a member's display name and avatar. Parents may edit their
// own profile and their children's; children may edit their own.
func (s *Service) UpdateProfile(ctx context.Context, p authz.Principal, member ids.UUID, name, avatar string) error {
	if member != p.UserID {
		if err := p.RequireParentOf(member); err != nil {
			return err
		}
	}
	name, err := CleanName(name, 60)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET display_name = $3, avatar = $4 WHERE family_id = $1 AND id = $2`,
			p.FamilyID, member, name, validAvatar(avatar))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return db.ErrNotFound
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "profile.update", TargetType: "user", TargetID: ids.String(member)})
	})
}

// UpdatePreferences changes the principal's own language and theme.
func (s *Service) UpdatePreferences(ctx context.Context, p authz.Principal, locale, theme string) error {
	if locale != "en" {
		locale = "de-CH"
	}
	switch theme {
	case "light", "dark", "system":
	default:
		theme = "system"
	}
	_, err := s.Pool.Exec(ctx, `UPDATE users SET locale = $3, theme = $4 WHERE family_id = $1 AND id = $2`, p.FamilyID, p.UserID, locale, theme)
	return err
}

// Delete permanently deletes the entire family including the ledger. It requires
// a parent and the exact family name as confirmation. Audit records are kept in
// anonymised form (actor removed) for operational accountability.
func (s *Service) Delete(ctx context.Context, p authz.Principal, confirmation string) ([]string, error) {
	if err := p.RequireParent(); err != nil {
		return nil, err
	}
	var keys []string
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockFamily(ctx, tx, p.FamilyID); err != nil {
			return err
		}
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM families WHERE id = $1`, p.FamilyID).Scan(&name); err != nil {
			return db.NotFound(err)
		}
		if strings.TrimSpace(confirmation) != name {
			return ErrConfirmation
		}
		rows, err := tx.Query(ctx, `SELECT storage_key FROM attachments WHERE family_id = $1`, p.FamilyID)
		if err != nil {
			return err
		}
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('sackgeld.family_purge', 'on', true)`); err != nil {
			return err
		}
		// Delete ledger rows explicitly first (single statements, so internal references are consistent).
		if _, err := tx.Exec(ctx, `DELETE FROM ledger_postings WHERE family_id = $1`, p.FamilyID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM ledger_transactions WHERE family_id = $1`, p.FamilyID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM families WHERE id = $1`, p.FamilyID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE audit_events SET actor_id = NULL, details = '{}' WHERE family_id = $1`, p.FamilyID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, Action: "family.delete", TargetType: "family", TargetID: ids.String(p.FamilyID)})
	})
	return keys, err
}
