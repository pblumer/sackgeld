package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Notification is an in-app inbox entry.
type Notification struct {
	ID        ids.UUID
	Kind      string
	Params    map[string]any
	Link      string
	CreatedAt time.Time
	Read      bool
}

// PushSender delivers a Web Push message; replaceable in tests.
type PushSender interface {
	Send(ctx context.Context, sub Subscription, payload []byte, vapidPublic, vapidPrivate, subject string) (int, error)
}

// Subscription is a stored Web Push subscription.
type Subscription struct {
	ID       ids.UUID
	UserID   ids.UUID
	Endpoint string
	P256dh   string
	Auth     string
	Locale   string
}

// Service manages the inbox, push subscriptions and outbox processing.
type Service struct {
	Pool    *pgxpool.Pool
	Clock   clock.Clock
	Log     *slog.Logger
	Push    PushSender
	BaseURL string
	// PushHosts lists allowed push service host suffixes (SSRF protection).
	PushHosts []string
	// Texts returns the generic, non-sensitive push body for a locale.
	Texts func(locale string) (title, body string)
}

// DefaultPushHosts are the push services of mainstream browsers.
var DefaultPushHosts = []string{
	"fcm.googleapis.com", "updates.push.services.mozilla.com", "push.services.mozilla.com",
	"web.push.apple.com", "push.apple.com", "notify.windows.com",
}

// ErrInvalidSubscription is returned for push endpoints outside the allow list.
var ErrInvalidSubscription = errors.New("invalid push subscription")

// List returns the principal's most recent notifications.
func (s *Service) List(ctx context.Context, p authz.Principal, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `SELECT id, kind, params, link, created_at, read_at IS NOT NULL FROM notifications
		WHERE family_id = $1 AND user_id = $2 ORDER BY created_at DESC LIMIT $3`, p.FamilyID, p.UserID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		var n Notification
		var params []byte
		if err := rows.Scan(&n.ID, &n.Kind, &params, &n.Link, &n.CreatedAt, &n.Read); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(params, &n.Params)
		out = append(out, n)
	}
	return out, rows.Err()
}

// Unread returns the number of unread notifications.
func (s *Service) Unread(ctx context.Context, p authz.Principal) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE family_id = $1 AND user_id = $2 AND read_at IS NULL`, p.FamilyID, p.UserID).Scan(&n)
	return n, err
}

// MarkRead marks one (valid id) or all notifications read.
func (s *Service) MarkRead(ctx context.Context, p authz.Principal, id ids.UUID) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notifications SET read_at = now() WHERE family_id = $1 AND user_id = $2 AND read_at IS NULL
		AND ($3::uuid IS NULL OR id = $3)`, p.FamilyID, p.UserID, id)
	return err
}

// ValidEndpoint checks that a push endpoint is an https URL of an allowed push service.
func (s *Service) ValidEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(endpoint) > 1000 {
		return false
	}
	host := strings.ToLower(u.Hostname())
	hosts := s.PushHosts
	if len(hosts) == 0 {
		hosts = DefaultPushHosts
	}
	for _, h := range hosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// Subscribe stores a push subscription for the principal's current device.
func (s *Service) Subscribe(ctx context.Context, p authz.Principal, endpoint, p256dh, auth string) error {
	if !s.ValidEndpoint(endpoint) || p256dh == "" || auth == "" || len(p256dh) > 200 || len(auth) > 100 {
		return ErrInvalidSubscription
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO push_subscriptions (id, family_id, user_id, device_id, endpoint, p256dh, auth)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (endpoint) DO UPDATE SET family_id = $2, user_id = $3, device_id = $4, p256dh = $6, auth = $7, failures = 0`,
		ids.New(), p.FamilyID, p.UserID, p.DeviceID, endpoint, p256dh, auth)
	return err
}

// Unsubscribe removes the principal's push subscription(s); all when endpoint is empty.
func (s *Service) Unsubscribe(ctx context.Context, p authz.Principal, endpoint string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND ($2 = '' OR endpoint = $2)`, p.UserID, endpoint)
	return err
}

// HasSubscription reports whether the principal has any push subscription.
func (s *Service) HasSubscription(ctx context.Context, p authz.Principal) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM push_subscriptions WHERE user_id = $1)`, p.UserID).Scan(&ok)
	return ok, err
}

// VAPIDKeys returns the instance's VAPID key pair, generating it on first use.
func (s *Service) VAPIDKeys(ctx context.Context) (public, private string, err error) {
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4711)`); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT (SELECT value FROM app_settings WHERE key = 'vapid_public'), (SELECT value FROM app_settings WHERE key = 'vapid_private')`).Scan(&public, &private)
		if err == nil && public != "" {
			return nil
		}
		priv, pub, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return err
		}
		public, private = pub, priv
		_, err = tx.Exec(ctx, `INSERT INTO app_settings (key, value) VALUES ('vapid_public', $1), ('vapid_private', $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, pub, priv)
		return err
	})
	return public, private, err
}

// ProcessOutbox materialises pending outbox events into inbox notifications and
// sends optional Web Push messages afterwards. Returns the number of processed events.
func (s *Service) ProcessOutbox(ctx context.Context, limit int) (int, error) {
	type job struct {
		sub Subscription
		url string
	}
	var jobs []job
	n := 0
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		jobs = nil
		n = 0
		rows, err := tx.Query(ctx, `SELECT id, family_id, payload, attempts FROM outbox_events
			WHERE processed_at IS NULL AND failed_at IS NULL AND available_at <= now()
			ORDER BY created_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
		if err != nil {
			return err
		}
		type item struct {
			id, family ids.UUID
			payload    []byte
			attempts   int
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.family, &it.payload, &it.attempts); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		for _, it := range items {
			subs, err := s.materialise(ctx, tx, it.id, it.family, it.payload)
			if err != nil {
				// Bounded retries with backoff; the financial transaction is unaffected.
				attempts := it.attempts + 1
				msg := err.Error()
				if attempts >= 8 {
					_, err = tx.Exec(ctx, `UPDATE outbox_events SET attempts = $2, last_error = $3, failed_at = now() WHERE id = $1`, it.id, attempts, msg)
				} else {
					// Outbox timing uses database time throughout (available_at defaults to now()).
					_, err = tx.Exec(ctx, `UPDATE outbox_events SET attempts = $2, last_error = $3,
						available_at = now() + make_interval(secs => $4) WHERE id = $1`,
						it.id, attempts, msg, float64(int(1)<<attempts*15))
				}
				if err != nil {
					return err
				}
				if s.Log != nil {
					s.Log.Warn("notification event failed", "event", ids.String(it.id), "attempts", attempts)
				}
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE outbox_events SET processed_at = now(), attempts = attempts + 1 WHERE id = $1`, it.id); err != nil {
				return err
			}
			var e Event
			_ = json.Unmarshal(it.payload, &e)
			for _, sub := range subs {
				jobs = append(jobs, job{sub: sub, url: e.Link})
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if len(jobs) > 0 && s.Push != nil {
		pub, priv, err := s.VAPIDKeys(ctx)
		if err != nil {
			return n, err
		}
		for _, j := range jobs {
			s.sendPush(ctx, j.sub, j.url, pub, priv)
		}
	}
	return n, nil
}

func (s *Service) materialise(ctx context.Context, tx pgx.Tx, eventID, family ids.UUID, payload []byte) ([]Subscription, error) {
	var e Event
	if err := json.Unmarshal(payload, &e); err != nil {
		return nil, fmt.Errorf("decode event: %w", err)
	}
	child, _ := ids.Parse(e.ChildID)
	params, err := json.Marshal(e.Params)
	if err != nil {
		return nil, err
	}
	if e.Kind == "" {
		return nil, errors.New("event without kind")
	}
	exclude, _ := ids.Parse(e.ExcludeUser) // zero UUID when absent: matches no user
	// Recipients are resolved inside the family only: assigned active parents and/or the active child.
	rows, err := tx.Query(ctx, `SELECT u.id FROM users u WHERE u.family_id = $1 AND u.status = 'active' AND u.id <> $4 AND (
			($2 IN ('child','both') AND u.id = $3)
			OR ($2 IN ('parents','both') AND u.role = 'parent' AND EXISTS (
				SELECT 1 FROM child_access a WHERE a.child_id = $3 AND a.parent_id = u.id AND a.revoked_at IS NULL)))`,
		family, e.Audience, child, exclude)
	if err != nil {
		return nil, err
	}
	users, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, err
	}
	var subs []Subscription
	for _, u := range users {
		if _, err := tx.Exec(ctx, `INSERT INTO notifications (id, family_id, user_id, kind, params, link, event_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (event_id, user_id) DO NOTHING`,
			ids.New(), family, u, e.Kind, params, e.Link, eventID); err != nil {
			return nil, err
		}
		srows, err := tx.Query(ctx, `SELECT s.id, s.user_id, s.endpoint, s.p256dh, s.auth, u.locale FROM push_subscriptions s
			JOIN users u ON u.id = s.user_id WHERE s.user_id = $1 AND s.family_id = $2`, u, family)
		if err != nil {
			return nil, err
		}
		for srows.Next() {
			var sub Subscription
			if err := srows.Scan(&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.Auth, &sub.Locale); err != nil {
				srows.Close()
				return nil, err
			}
			subs = append(subs, sub)
		}
		srows.Close()
	}
	return subs, nil
}

func (s *Service) sendPush(ctx context.Context, sub Subscription, link, pub, priv string) {
	if !s.ValidEndpoint(sub.Endpoint) {
		return
	}
	title, body := "Sackgeld", "Sackgeld"
	if s.Texts != nil {
		title, body = s.Texts(sub.Locale)
	}
	// The payload deliberately contains no amounts, names or descriptions (shared lock screens).
	payload, _ := json.Marshal(map[string]string{"title": title, "body": body, "url": link})
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	status, err := s.Push.Send(cctx, sub, payload, pub, priv, s.BaseURL)
	switch {
	case status == http.StatusGone || status == http.StatusNotFound:
		_, _ = s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, sub.ID)
	case err != nil || status >= 400:
		_, _ = s.Pool.Exec(ctx, `UPDATE push_subscriptions SET failures = failures + 1 WHERE id = $1`, sub.ID)
		_, _ = s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1 AND failures >= 10`, sub.ID)
		if s.Log != nil {
			s.Log.Warn("push delivery failed", "status", status)
		}
	}
}

// WebPush sends messages using the Web Push protocol with VAPID.
type WebPush struct{}

// Send implements PushSender.
func (WebPush) Send(ctx context.Context, sub Subscription, payload []byte, vapidPublic, vapidPrivate, subject string) (int, error) {
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &webpush.Options{Subscriber: subject, VAPIDPublicKey: vapidPublic, VAPIDPrivateKey: vapidPrivate, TTL: 3600, Urgency: webpush.UrgencyNormal})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
