// Package testkit provides fixtures for integration tests against a real PostgreSQL database.
package testkit

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/migrations"
)

// Env is a migrated test database with a controllable clock.
type Env struct {
	T     testing.TB
	Pool  *pgxpool.Pool
	Clock *clock.Fixed
}

// New creates a fresh database. The clock starts at 2026-03-02 09:00 Europe/Zurich (a Monday).
func New(t testing.TB) *Env {
	pool := db.NewTestDB(t, migrations.FS)
	zrh, _ := time.LoadLocation("Europe/Zurich")
	return &Env{T: t, Pool: pool, Clock: clock.NewFixed(time.Date(2026, 3, 2, 9, 0, 0, 0, zrh))}
}

// Family is a created test family.
type Family struct {
	ID     ids.UUID
	Parent authz.Principal
}

// Family creates a family with one parent.
func (e *Env) Family(name string) Family {
	e.T.Helper()
	ctx := context.Background()
	var fam, parent ids.UUID
	err := db.InTx(ctx, e.Pool, func(tx pgx.Tx) error {
		var err error
		fam, parent, err = family.CreateFamily(ctx, tx, name, "Parent "+name, "de-CH", false)
		return err
	})
	if err != nil {
		e.T.Fatal(err)
	}
	return Family{ID: fam, Parent: e.Principal(parent)}
}

// Principal loads the current principal of a user.
func (e *Env) Principal(user ids.UUID) authz.Principal {
	e.T.Helper()
	p, err := identity.LoadPrincipal(context.Background(), e.Pool, user)
	if err != nil {
		e.T.Fatal(err)
	}
	return p
}

// Child adds a child to the family (granted to all parents) and returns the child principal.
func (e *Env) Child(f *Family, name string) authz.Principal {
	e.T.Helper()
	fs := &family.Service{Pool: e.Pool}
	id, err := fs.AddChild(context.Background(), f.Parent, name, "star", true)
	if err != nil {
		e.T.Fatal(err)
	}
	f.Parent = e.Principal(f.Parent.UserID)
	return e.Principal(id)
}

// AddParent inserts a second parent with access to the given children.
func (e *Env) AddParent(f *Family, name string, children ...ids.UUID) authz.Principal {
	e.T.Helper()
	ctx := context.Background()
	id := ids.New()
	if err := family.InsertUser(ctx, e.Pool, f.ID, id, authz.Parent, name, "de-CH", "coin"); err != nil {
		e.T.Fatal(err)
	}
	for _, c := range children {
		if _, err := e.Pool.Exec(ctx, `INSERT INTO child_access (family_id, child_id, parent_id) VALUES ($1, $2, $3)`, f.ID, c, id); err != nil {
			e.T.Fatal(err)
		}
	}
	return e.Principal(id)
}

// Balances returns the child's balances.
func (e *Env) Balances(f Family, child ids.UUID) ledger.Balances {
	e.T.Helper()
	b, err := ledger.ChildBalances(context.Background(), e.Pool, f.ID, child)
	if err != nil {
		e.T.Fatal(err)
	}
	return b
}

// CHF converts francs to an Amount.
func CHF(francs float64) money.Amount { return money.Amount(francs*100 + 0.5) }

// Key returns a unique idempotency key.
func Key() string { return ids.Token(12) }

// Verify fails the test if ledger verification finds problems.
func (e *Env) Verify() {
	e.T.Helper()
	f, err := ledger.Verify(context.Background(), e.Pool)
	if err != nil {
		e.T.Fatal(err)
	}
	for _, x := range f {
		e.T.Errorf("ledger verification: %s: %s", x.Check, x.Detail)
	}
}
