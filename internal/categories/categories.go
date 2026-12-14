// Package categories manages localized default and family-specific spending categories.
package categories

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Builtin is a default category with a translation key "category.<Key>".
type Builtin struct {
	Key  string
	Icon string
}

// Defaults are seeded for every new family.
var Defaults = []Builtin{
	{"gaming", "gamepad"}, {"toys", "puzzle"}, {"books", "book"}, {"food", "cup"},
	{"sweets", "candy"}, {"clothing", "shirt"}, {"sports", "ball"}, {"entertainment", "ticket"},
	{"technology", "chip"}, {"transport", "bus"}, {"gifts", "gift"}, {"school", "pencil"},
	{"other", "tag"},
}

// Icons lists icon keys selectable for custom categories.
var Icons = []string{"tag", "gamepad", "puzzle", "book", "cup", "candy", "shirt", "ball", "ticket", "chip", "bus", "gift", "pencil", "star", "heart", "music", "paw", "leaf"}

// Category is a spending category.
type Category struct {
	ID         ids.UUID
	BuiltinKey string
	Name       string
	Icon       string
	Archived   bool
	SortOrder  int
}

// Label returns the display label: custom name or translated built-in name.
func (c Category) Label(t func(string) string) string {
	if c.Name != "" {
		return c.Name
	}
	if c.BuiltinKey != "" {
		return t("category." + c.BuiltinKey)
	}
	return ""
}

// ErrInvalid is returned for invalid category input.
var ErrInvalid = errors.New("invalid category")

// Seed creates the default categories for a family.
func Seed(ctx context.Context, q db.Querier, family ids.UUID) error {
	for i, d := range Defaults {
		if _, err := q.Exec(ctx, `INSERT INTO categories (id, family_id, builtin_key, icon, sort_order) VALUES ($1, $2, $3, $4, $5)`,
			ids.New(), family, d.Key, d.Icon, (i+1)*10); err != nil {
			return err
		}
	}
	return nil
}

// Service manages categories.
type Service struct {
	Pool *pgxpool.Pool
}

// List returns the family's categories, optionally including archived ones.
func (s *Service) List(ctx context.Context, p authz.Principal, includeArchived bool) ([]Category, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, coalesce(builtin_key, ''), coalesce(name, ''), icon, archived_at IS NOT NULL, sort_order
		FROM categories WHERE family_id = $1 AND ($2 OR archived_at IS NULL) ORDER BY sort_order, created_at`, p.FamilyID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.BuiltinKey, &c.Name, &c.Icon, &c.Archived, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Recent returns up to n categories most recently used by the child for expenses.
func (s *Service) Recent(ctx context.Context, p authz.Principal, child ids.UUID, n int) ([]ids.UUID, error) {
	if err := p.RequireChildAccess(child); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT category_id FROM ledger_transactions
		WHERE family_id = $1 AND child_id = $2 AND category_id IS NOT NULL AND classification = 'expense' AND type <> 'refund'
		GROUP BY category_id ORDER BY count(*) DESC, max(created_at) DESC LIMIT $3`, p.FamilyID, child, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ids.UUID
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Validate checks that a category belongs to the family and is not archived.
func Validate(ctx context.Context, q db.Querier, family, id ids.UUID) error {
	if !id.Valid {
		return nil
	}
	var ok bool
	err := q.QueryRow(ctx, `SELECT archived_at IS NULL FROM categories WHERE family_id = $1 AND id = $2`, family, id).Scan(&ok)
	if err != nil || !ok {
		return ErrInvalid
	}
	return nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", ErrInvalid
	}
	return name, nil
}

func validIcon(icon string) string {
	for _, i := range Icons {
		if i == icon {
			return icon
		}
	}
	return "tag"
}

// Create adds a family-specific category (parents only).
func (s *Service) Create(ctx context.Context, p authz.Principal, name, icon string) (ids.UUID, error) {
	if err := p.RequireParent(); err != nil {
		return ids.UUID{}, err
	}
	name, err := cleanName(name)
	if err != nil {
		return ids.UUID{}, err
	}
	id := ids.New()
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO categories (id, family_id, name, icon, sort_order) VALUES ($1, $2, $3, $4, 500)`,
			id, p.FamilyID, name, validIcon(icon)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "category.create", TargetType: "category", TargetID: ids.String(id)})
	})
	return id, err
}

// Update renames a category and changes its icon (parents only). An empty name
// on a built-in category restores the localized default name.
func (s *Service) Update(ctx context.Context, p authz.Principal, id ids.UUID, name, icon string) error {
	if err := p.RequireParent(); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var builtin *string
		if err := tx.QueryRow(ctx, `SELECT builtin_key FROM categories WHERE family_id = $1 AND id = $2 FOR UPDATE`, p.FamilyID, id).Scan(&builtin); err != nil {
			return db.NotFound(err)
		}
		var namePtr *string
		if strings.TrimSpace(name) != "" {
			n, err := cleanName(name)
			if err != nil {
				return err
			}
			namePtr = &n
		} else if builtin == nil {
			return ErrInvalid
		}
		if _, err := tx.Exec(ctx, `UPDATE categories SET name = $3, icon = $4 WHERE family_id = $1 AND id = $2`,
			p.FamilyID, id, namePtr, validIcon(icon)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "category.update", TargetType: "category", TargetID: ids.String(id)})
	})
}

// SetArchived archives or restores a category. Archived categories remain visible on
// existing transactions but cannot be chosen for new ones.
func (s *Service) SetArchived(ctx context.Context, p authz.Principal, id ids.UUID, archived bool) error {
	if err := p.RequireParent(); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE categories SET archived_at = CASE WHEN $3 THEN now() ELSE NULL END
			WHERE family_id = $1 AND id = $2`, p.FamilyID, id, archived)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return db.ErrNotFound
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "category.archive", TargetType: "category", TargetID: ids.String(id), Details: map[string]any{"archived": archived}})
	})
}
