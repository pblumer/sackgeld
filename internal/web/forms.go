package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/attachments"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
)

// errKeys maps domain errors to user-facing translation keys.
var errKeys = []struct {
	err error
	key string
}{
	{ledger.ErrInsufficientFunds, "error.insufficient_funds"},
	{ledger.ErrInvalidType, "error.invalid_type"},
	{ledger.ErrFundsReserved, "error.funds_reserved"},
	{ledger.ErrInvalidAccounts, "error.invalid_accounts"},
	{ledger.ErrIdempotencyConflict, "error.duplicate_submission"},
	{ledger.ErrAlreadyReversed, "error.already_reversed"},
	{ledger.ErrNotReversible, "error.not_reversible"},
	{ledger.ErrRefundExceeds, "error.refund_exceeds"},
	{ledger.ErrNotRefundable, "error.not_refundable"},
	{ledger.ErrInvalidDescription, "error.description_required"},
	{ledger.ErrFutureDate, "error.future_date"},
	{money.ErrInvalid, "error.amount_invalid"},
	{money.ErrNotPositive, "error.amount_positive"},
	{money.ErrOutOfRange, "error.amount_range"},
	{cash.ErrNoDifference, "error.no_difference"},
	{cash.ErrReasonRequired, "error.reason_required"},
	{cash.ErrBalanceChanged, "error.balance_changed"},
	{spending.ErrInvalidFunding, "error.invalid_funding"},
	{spending.ErrNotCorrectable, "error.not_correctable"},
	{savings.ErrInvalid, "error.goal_invalid"},
	{savings.ErrClosed, "error.goal_closed"},
	{savings.ErrHasBalance, "error.goal_has_balance"},
	{savings.ErrHasReservation, "error.goal_has_reservation"},
	{savings.ErrInvalidLink, "error.invalid_link"},
	{requests.ErrInvalidTransition, "error.request_transition"},
	{requests.ErrAmountMismatch, "error.amount_mismatch"},
	{requests.ErrInvalid, "error.request_invalid"},
	{allowance.ErrInvalid, "error.allowance_invalid"},
	{allowance.ErrBacklogPending, "error.allowance_backlog"},
	{allowance.ErrEnded, "error.allowance_ended"},
	{allowance.ErrInvalidSchedule, "error.schedule_invalid"},
	{categories.ErrInvalid, "error.category_invalid"},
	{family.ErrInvalidName, "error.name_invalid"},
	{family.ErrLastParent, "error.last_parent"},
	{family.ErrSelf, "error.self"},
	{family.ErrConfirmation, "error.confirmation"},
	{identity.ErrInvalidInvitation, "error.invitation_invalid"},
	{identity.ErrInvalidRecovery, "error.recovery_invalid"},
	{identity.ErrCurrentDevice, "error.current_device"},
	{identity.ErrAuthFailed, "error.auth_failed"},
	{identity.ErrInvalidCeremony, "error.ceremony"},
	{attachments.ErrTooLarge, "error.file_too_large"},
	{attachments.ErrUnsupported, "error.file_unsupported"},
	{attachments.ErrQuotaExceeded, "error.quota"},
	{notifications.ErrInvalidSubscription, "error.push_invalid"},
}

// errKey returns the translation key for a user-correctable error, or "".
func errKey(err error) string {
	for _, e := range errKeys {
		if errors.Is(err, e.err) {
			return e.key
		}
	}
	return ""
}

// formErr reports whether err is a user-correctable validation error.
func formErr(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	if errors.Is(err, authz.ErrForbidden) || errors.Is(err, db.ErrNotFound) {
		return "", false
	}
	k := errKey(err)
	return k, k != ""
}

func formAmount(r *http.Request, field string) (money.Amount, string) {
	a, err := money.Parse(r.FormValue(field))
	if err != nil {
		return 0, "error.amount_invalid"
	}
	if a <= 0 {
		return 0, "error.amount_positive"
	}
	if a > money.MaxTransaction {
		return 0, "error.amount_range"
	}
	return a, ""
}

func formDate(r *http.Request, field string, def time.Time) (time.Time, string) {
	v := strings.TrimSpace(r.FormValue(field))
	if v == "" {
		return def, ""
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return def, "error.date_invalid"
	}
	return t, ""
}

func formOptDate(r *http.Request, field string) (*time.Time, string) {
	v := strings.TrimSpace(r.FormValue(field))
	if v == "" {
		return nil, ""
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil, "error.date_invalid"
	}
	return &t, ""
}

func formUUID(r *http.Request, field string) ids.UUID {
	u, _ := ids.Parse(strings.TrimSpace(r.FormValue(field)))
	return u
}

func pathUUID(r *http.Request, name string) (ids.UUID, bool) {
	return ids.Parse(r.PathValue(name))
}

func formInt(r *http.Request, field string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(r.FormValue(field)))
	if err != nil {
		return def
	}
	return v
}

// idemKey returns the form's idempotency key or a fresh one.
func idemKey(r *http.Request, prefix string) string {
	k := strings.TrimSpace(r.FormValue("idempotency_key"))
	if k == "" || len(k) > 64 {
		k = ids.Token(16)
	}
	return prefix + ":" + k
}
