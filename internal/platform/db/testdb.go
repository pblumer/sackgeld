package db

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestDatabaseURLEnv names the environment variable with an admin connection URL
// used by integration tests to create throwaway databases.
const TestDatabaseURLEnv = "SACKGELD_TEST_DATABASE_URL"

// NewTestDB creates an isolated, migrated database for one test and drops it afterwards.
// Integration tests are skipped when SACKGELD_TEST_DATABASE_URL is unset, unless
// SACKGELD_REQUIRE_DB=1, in which case they fail (used in CI).
func NewTestDB(t testing.TB, migrations fs.FS) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv(TestDatabaseURLEnv)
	if base == "" {
		if os.Getenv("SACKGELD_REQUIRE_DB") == "1" {
			t.Fatalf("%s not set", TestDatabaseURLEnv)
		}
		t.Skipf("integration test skipped: %s not set", TestDatabaseURLEnv)
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect admin db: %v", err)
	}
	defer admin.Close(ctx)
	name := "sgt_" + strings.ToLower(strings.ReplaceAll(randomSuffix(), "-", ""))
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test db: %v", err)
	}
	cfg, err := pgx.ParseConfig(base)
	if err != nil {
		t.Fatal(err)
	}
	url := replaceDB(base, cfg.Database, name)
	pool, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, pool, migrations, nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		c, err := pgx.Connect(context.Background(), base)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return pool
}

func randomSuffix() string {
	b := make([]byte, 8)
	f, err := os.Open("/dev/urandom")
	if err == nil {
		_, _ = f.Read(b)
		f.Close()
	}
	return fmt.Sprintf("%x", b)
}

func replaceDB(url, oldDB, newDB string) string {
	if i := strings.LastIndex(url, "/"+oldDB); i >= 0 {
		return url[:i] + "/" + newDB + url[i+1+len(oldDB):]
	}
	return url
}
