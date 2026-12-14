// Command sackgeld-admin performs operator tasks.
//
//	sackgeld-admin migrate          apply database migrations
//	sackgeld-admin verify-ledger    read-only ledger integrity check (exit 1 on findings)
//	sackgeld-admin setup-link       create a one-time family setup link (24 h)
//	sackgeld-admin scheduler-status show allowance scheduler health
//	sackgeld-admin demo-seed        create a fictional demo family (development only)
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"
	_ "time/tzdata" // embedded time zone database (Europe/Zurich) for minimal images

	"github.com/pblumer/sackgeld/internal/app"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/config"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/migrations"
)

const usage = `usage: sackgeld-admin <command>

commands:
  migrate           apply database migrations
  verify-ledger     read-only ledger integrity check (exit code 1 on findings)
  setup-link        create a one-time family setup link (valid 24 hours)
  scheduler-status  show allowance scheduler health
  demo-seed         create a fictional demo family (requires SACKGELD_ENV=development)`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	code, err := run(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "sackgeld-admin:", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func run(cmd string) (int, error) {
	cfg, err := config.Load()
	if err != nil {
		return 1, err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return 1, err
	}
	defer pool.Close()

	switch cmd {
	case "migrate":
		return 0, db.Migrate(ctx, pool, migrations.FS, log)
	case "verify-ledger":
		findings, err := ledger.Verify(ctx, pool)
		if err != nil {
			return 1, err
		}
		if len(findings) == 0 {
			fmt.Printf("ledger OK (%d checks passed)\n", len(ledger.CheckNames()))
			return 0, nil
		}
		for _, f := range findings {
			fmt.Printf("FINDING %s: %s\n", f.Check, f.Detail)
		}
		return 1, fmt.Errorf("%d ledger findings", len(findings))
	case "setup-link":
		svc, err := app.Services(cfg, pool, clock.System{}, log, nil)
		if err != nil {
			return 1, err
		}
		token, err := svc.Identity.CreateSetupInvitation(ctx)
		if err != nil {
			return 1, err
		}
		fmt.Println("One-time family setup link (valid 24 hours, keep it secret):")
		fmt.Println(cfg.Origin() + "/setup?token=" + token)
		return 0, nil
	case "scheduler-status":
		svc, err := app.Services(cfg, pool, clock.System{}, log, nil)
		if err != nil {
			return 1, err
		}
		h, err := svc.Allowance.Health(ctx)
		if err != nil {
			return 1, err
		}
		fmt.Printf("overdue occurrences: %d\nfailed (retrying): %d\n", h.Overdue, h.FailedPending)
		if h.OldestOverdue != nil {
			fmt.Printf("oldest overdue since: %s\n", h.OldestOverdue.Format(time.RFC3339))
		}
		if h.Overdue > 0 || h.FailedPending > 0 {
			return 1, nil
		}
		return 0, nil
	case "demo-seed":
		if cfg.Production() {
			return 1, fmt.Errorf("demo-seed is only allowed with SACKGELD_ENV=development")
		}
		svc, err := app.Services(cfg, pool, clock.System{}, log, nil)
		if err != nil {
			return 1, err
		}
		return 0, seedDemo(ctx, svc)
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2, nil
	}
}
