// Package ledger implements the balanced double-entry ledger that is the
// authoritative source of all financial truth in Sackgeld.
//
// Every ledger transaction moves a positive amount from a source account to a
// destination account and is persisted as two postings (-amount, +amount) that
// sum to zero. Transactions are immutable; corrections are new transactions.
package ledger

import (
	"errors"
	"time"

	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// AccountKind distinguishes child asset accounts from family system accounts.
type AccountKind string

const (
	Pocket     AccountKind = "pocket"     // parent-managed pocket money account
	Cash       AccountKind = "cash"       // physical cash wallet
	Savings    AccountKind = "savings"    // savings pot of one goal
	External   AccountKind = "external"   // system counterparty: outside world (income sources, expenses)
	Adjustment AccountKind = "adjustment" // system counterparty: opening balances, reconciliation
)

// IsAsset reports whether the account holds child wealth.
func (k AccountKind) IsAsset() bool { return k == Pocket || k == Cash || k == Savings }

// Type is the business type of a ledger transaction.
type Type string

const (
	OpeningBalance      Type = "opening_balance"
	Allowance           Type = "allowance"
	ManualAllowance     Type = "manual_allowance"
	Deposit             Type = "deposit"
	Gift                Type = "gift"
	Reward              Type = "reward"
	CashPayout          Type = "cash_payout"
	CashReturn          Type = "cash_return"
	CashExpense         Type = "cash_expense"
	CashIncome          Type = "cash_income"
	Purchase            Type = "purchase"
	Refund              Type = "refund"
	SavingsContribution Type = "savings_contribution"
	SavingsWithdrawal   Type = "savings_withdrawal"
	SavingsGoalPurchase Type = "savings_goal_purchase"
	Reversal            Type = "reversal"
	CashAdjustment      Type = "cash_adjustment"
)

// AllTypes lists every transaction type in display order.
var AllTypes = []Type{
	Allowance, ManualAllowance, Deposit, Gift, Reward, CashIncome, OpeningBalance,
	CashPayout, CashReturn, SavingsContribution, SavingsWithdrawal,
	Purchase, CashExpense, SavingsGoalPurchase, Refund, Reversal, CashAdjustment,
}

// Classification groups transaction types for analytics.
type Classification string

const (
	Income       Classification = "income"
	Expense      Classification = "expense"
	Transfer     Classification = "transfer"
	AdjustmentCl Classification = "adjustment"
)

// rule describes which account kinds a type may move money between.
type rule struct {
	class Classification
	src   []AccountKind
	dst   []AccountKind
}

var rules = map[Type]rule{
	OpeningBalance:      {AdjustmentCl, []AccountKind{Adjustment}, []AccountKind{Pocket, Cash}},
	Allowance:           {Income, []AccountKind{External}, []AccountKind{Pocket}},
	ManualAllowance:     {Income, []AccountKind{External}, []AccountKind{Pocket}},
	Deposit:             {Income, []AccountKind{External}, []AccountKind{Pocket}},
	Gift:                {Income, []AccountKind{External}, []AccountKind{Pocket, Cash}},
	Reward:              {Income, []AccountKind{External}, []AccountKind{Pocket, Cash}},
	CashIncome:          {Income, []AccountKind{External}, []AccountKind{Cash}},
	CashPayout:          {Transfer, []AccountKind{Pocket}, []AccountKind{Cash}},
	CashReturn:          {Transfer, []AccountKind{Cash}, []AccountKind{Pocket}},
	CashExpense:         {Expense, []AccountKind{Cash}, []AccountKind{External}},
	Purchase:            {Expense, []AccountKind{Pocket, Savings}, []AccountKind{External}},
	SavingsGoalPurchase: {Expense, []AccountKind{Savings}, []AccountKind{External}},
	Refund:              {Expense, []AccountKind{External}, []AccountKind{Pocket, Cash, Savings}},
	SavingsContribution: {Transfer, []AccountKind{Pocket}, []AccountKind{Savings}},
	SavingsWithdrawal:   {Transfer, []AccountKind{Savings}, []AccountKind{Pocket}},
	CashAdjustment:      {AdjustmentCl, []AccountKind{Adjustment, Cash}, []AccountKind{Adjustment, Cash}},
	// Reversal: accounts and classification are derived from the original transaction.
	Reversal: {"", nil, nil},
}

// ClassOf returns the classification of a non-reversal transaction type.
func ClassOf(t Type) (Classification, bool) {
	r, ok := rules[t]
	if !ok || t == Reversal {
		return "", false
	}
	return r.class, true
}

// IsExpenseType reports whether a transaction of type t can be refunded.
func IsExpenseType(t Type) bool {
	return t == CashExpense || t == Purchase || t == SavingsGoalPurchase
}

func allowed(kinds []AccountKind, k AccountKind) bool {
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}

// Actor identifies who initiated a transaction.
type Actor struct {
	UserID ids.UUID
	// Child is true when the actor is the child itself (child-entered record).
	Child bool
	// System is true for automated transactions (scheduler).
	System bool
}

// PostRequest describes a transaction to commit.
type PostRequest struct {
	FamilyID       ids.UUID
	ChildID        ids.UUID
	Type           Type
	Amount         money.Amount
	Currency       money.Currency
	Source         ids.UUID
	Dest           ids.UUID
	EffectiveDate  time.Time
	Actor          Actor
	Description    string
	Notes          string
	CategoryID     ids.UUID
	SavingsGoalID  ids.UUID
	RequestID      ids.UUID
	OriginalID     ids.UUID
	OccurrenceID   ids.UUID
	IdempotencyKey string
	// ConsumeReservation, when valid, is the reservation whose funds this
	// transaction is allowed to use (request execution).
	ConsumeReservation ids.UUID
}

// Transaction is a committed ledger transaction.
type Transaction struct {
	ID             ids.UUID
	FamilyID       ids.UUID
	ChildID        ids.UUID
	Type           Type
	Class          Classification
	Currency       money.Currency
	Amount         money.Amount
	EffectiveDate  time.Time
	CreatedAt      time.Time
	ActorID        ids.UUID
	ActorName      string
	Origin         string
	EnteredByChild bool
	Description    string
	Notes          string
	CategoryID     ids.UUID
	Source         ids.UUID
	Dest           ids.UUID
	SourceKind     AccountKind
	DestKind       AccountKind
	SavingsGoalID  ids.UUID
	RequestID      ids.UUID
	OriginalID     ids.UUID
	IdempotencyKey string
	// WealthDelta is the effect on the child's total wealth (asset accounts).
	WealthDelta money.Amount
}

// Errors returned by the ledger. They are safe to show (translated) to users.
var (
	ErrInsufficientFunds   = errors.New("insufficient funds")
	ErrFundsReserved       = errors.New("funds are reserved for approved requests")
	ErrInvalidAccounts     = errors.New("invalid accounts for transaction type")
	ErrInvalidType         = errors.New("invalid transaction type")
	ErrIdempotencyConflict = errors.New("idempotency key reused for a different transaction")
	ErrAlreadyReversed     = errors.New("transaction already reversed")
	ErrNotReversible       = errors.New("transaction cannot be reversed")
	ErrRefundExceeds       = errors.New("refund exceeds refundable amount")
	ErrNotRefundable       = errors.New("transaction cannot be refunded")
	ErrInvalidDescription  = errors.New("description required")
	ErrFutureDate          = errors.New("effective date must not be in the future")
)
