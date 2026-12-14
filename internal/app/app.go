// Package app wires the modules into a running application: services, the HTTP
// server and the database-backed background workers.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/analytics"
	"github.com/pblumer/sackgeld/internal/attachments"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/exports"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/i18n"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/config"
	"github.com/pblumer/sackgeld/internal/platform/httpx"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/web"
)

// Services builds all application services.
func Services(cfg config.Config, pool *pgxpool.Pool, clk clock.Clock, log *slog.Logger, texts *i18n.Bundle) (web.Services, error) {
	wa, err := identity.NewWebAuthn(cfg.RPID(), cfg.Origin())
	if err != nil {
		return web.Services{}, err
	}
	led := &ledger.Service{Clock: clk}
	sav := &savings.Service{Pool: pool, Ledger: led, Clock: clk}
	push := &notifications.Service{Pool: pool, Clock: clk, Log: log, Push: notifications.WebPush{}, BaseURL: cfg.Origin(), PushHosts: cfg.PushHosts}
	if texts != nil {
		push.Texts = func(locale string) (string, string) {
			return texts.T(locale, "push.generic_title"), texts.T(locale, "push.generic_body")
		}
	}
	return web.Services{
		Pool:          pool,
		Clock:         clk,
		Ledger:        led,
		Identity:      &identity.Service{Pool: pool, WebAuthn: wa, Clock: clk},
		Family:        &family.Service{Pool: pool},
		Categories:    &categories.Service{Pool: pool},
		Cash:          &cash.Service{Pool: pool, Ledger: led},
		Spending:      &spending.Service{Pool: pool, Ledger: led},
		Savings:       sav,
		Allowance:     &allowance.Service{Pool: pool, Ledger: led, Savings: sav, Clock: clk, Log: log},
		Requests:      &requests.Service{Pool: pool, Ledger: led, Savings: sav, Clock: clk},
		Analytics:     &analytics.Service{Pool: pool},
		Notifications: push,
		Attachments:   &attachments.Service{Pool: pool, Dir: cfg.DataDir + "/attachments", MaxBytes: cfg.MaxUploadBytes, FamilyQuota: cfg.AttachmentQuota},
		Exports:       &exports.Service{Pool: pool},
	}, nil
}

// Workers runs the database-backed background jobs until ctx is cancelled.
// Every job is safe to run concurrently in several instances: work is claimed
// with row locks (FOR UPDATE SKIP LOCKED) and committed idempotently.
type Workers struct {
	S        web.Services
	Limiter  *httpx.RateLimiter
	Log      *slog.Logger
	Interval time.Duration
}

// Run executes the job loop.
func (w Workers) Run(ctx context.Context) {
	tick := time.NewTicker(w.Interval)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	w.once(ctx)
	w.cleanup(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			w.once(ctx)
		case <-cleanup.C:
			w.cleanup(ctx)
		}
	}
}

func (w Workers) once(ctx context.Context) {
	if n, err := w.S.Allowance.ProcessDue(ctx, 200); err != nil {
		w.Log.Error("allowance scheduler", "error", err)
	} else if n > 0 {
		w.Log.Info("allowance scheduler", "executed", n)
	}
	if n, err := w.S.Requests.ExpireDue(ctx); err != nil {
		w.Log.Error("request expiry", "error", err)
	} else if n > 0 {
		w.Log.Info("request expiry", "expired", n)
	}
	if _, err := w.S.Notifications.ProcessOutbox(ctx, 200); err != nil {
		w.Log.Error("outbox", "error", err)
	}
}

func (w Workers) cleanup(ctx context.Context) {
	if err := w.S.Identity.CleanupExpired(ctx); err != nil {
		w.Log.Error("cleanup sessions", "error", err)
	}
	if w.Limiter != nil {
		if err := w.Limiter.Cleanup(ctx); err != nil {
			w.Log.Error("cleanup rate limits", "error", err)
		}
	}
	if n, err := w.S.Attachments.CleanupOrphans(ctx, 24*time.Hour); err != nil {
		w.Log.Error("cleanup attachments", "error", err)
	} else if n > 0 {
		w.Log.Info("cleanup attachments", "removed", n)
	}
}
