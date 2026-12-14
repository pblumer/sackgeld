package integration

import (
	"context"
	"testing"
	"time"

	"github.com/pblumer/sackgeld/internal/platform/httpx"
)

// TestBackgroundJobsRun executes every background job against a real database
// (regression test: the session cleanup query once failed on parameter types).
func TestBackgroundJobsRun(t *testing.T) {
	w := newWebEnv(t)
	ctx := context.Background()
	fam := w.Family("J")
	child := w.Child(&fam, "Tim")
	if _, _, err := w.svc.Identity.CreateDeviceInvitation(ctx, fam.Parent, child.UserID); err != nil {
		t.Fatal(err)
	}
	w.loginParent(fam.Parent)
	w.Clock.Advance(400 * 24 * time.Hour)
	if err := w.svc.Identity.CleanupExpired(ctx); err != nil {
		t.Fatalf("CleanupExpired: %v", err)
	}
	var sessions, invitations int
	_ = w.Pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&sessions)
	_ = w.Pool.QueryRow(ctx, `SELECT count(*) FROM invitations`).Scan(&invitations)
	if sessions != 0 || invitations != 0 {
		t.Fatalf("expired sessions=%d invitations=%d remain", sessions, invitations)
	}
	if err := (&httpx.RateLimiter{DB: w.Pool}).Cleanup(ctx); err != nil {
		t.Fatalf("rate limit cleanup: %v", err)
	}
	if _, err := w.svc.Attachments.CleanupOrphans(ctx, time.Hour); err != nil {
		t.Fatalf("attachment cleanup: %v", err)
	}
	if _, err := w.svc.Notifications.ProcessOutbox(ctx, 100); err != nil {
		t.Fatalf("outbox: %v", err)
	}
	if _, err := w.svc.Requests.ExpireDue(ctx); err != nil {
		t.Fatalf("request expiry: %v", err)
	}
	if _, err := w.svc.Allowance.ProcessDue(ctx, 100); err != nil {
		t.Fatalf("allowance: %v", err)
	}
	w.Verify()
}
