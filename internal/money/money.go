// Package money implements monetary amounts as signed integer minor units.
//
// Floating point numbers are never used for money. CHF 10.50 is Amount(1050).
package money

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Amount is a signed amount in minor units (Rappen for CHF).
type Amount int64

// Currency is an ISO 4217 currency code.
type Currency string

// CHF is the only supported currency in the beta.
const CHF Currency = "CHF"

// MaxTransaction is the largest amount a single transaction may move (CHF 1'000'000.00).
const MaxTransaction Amount = 100_000_000

// MaxAllowance is the largest recurring allowance amount (CHF 100'000.00).
const MaxAllowance Amount = 10_000_000

var (
	// ErrInvalid is returned for unparsable amounts.
	ErrInvalid = errors.New("invalid amount")
	// ErrOutOfRange is returned for amounts outside the permitted range.
	ErrOutOfRange = errors.New("amount out of range")
	// ErrNotPositive is returned when a positive amount is required.
	ErrNotPositive = errors.New("amount must be positive")
	// ErrUnsupportedCurrency is returned for currencies other than CHF.
	ErrUnsupportedCurrency = errors.New("unsupported currency")
	// ErrOverflow is returned when arithmetic would overflow.
	ErrOverflow = errors.New("amount overflow")
)

// ValidateCurrency checks that the currency is supported.
func ValidateCurrency(c Currency) error {
	if c != CHF {
		return ErrUnsupportedCurrency
	}
	return nil
}

// ValidateTransaction checks that a is a positive amount within the transaction limit.
func ValidateTransaction(a Amount) error {
	if a <= 0 {
		return ErrNotPositive
	}
	if a > MaxTransaction {
		return ErrOutOfRange
	}
	return nil
}

// Add returns a+b or ErrOverflow.
func Add(a, b Amount) (Amount, error) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, ErrOverflow
	}
	return s, nil
}

// Sub returns a-b or ErrOverflow.
func Sub(a, b Amount) (Amount, error) {
	if b == -b && b != 0 { // math.MinInt64
		return 0, ErrOverflow
	}
	return Add(a, -b)
}

// Percent returns floor(a * basisPoints / 10000) for non-negative a.
// Rounding is always towards zero so that percentage allocations never create money.
func Percent(a Amount, basisPoints int64) (Amount, error) {
	if a < 0 || basisPoints < 0 || basisPoints > 10000 {
		return 0, ErrOutOfRange
	}
	if a > MaxTransaction*100 {
		return 0, ErrOverflow
	}
	return Amount(int64(a) * basisPoints / 10000), nil
}

// Parse parses user input such as "10", "10.5", "10.50", "10,50", "1'234.50" or "CHF 3.20".
// At most two fraction digits are accepted. Negative values are rejected; callers
// express direction through the operation, not the sign.
func Parse(s string) (Amount, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "CHF"), "Fr.")
	s = strings.TrimSpace(s)
	for _, r := range []string{"'", "’", " ", " ", " ", "_"} {
		s = strings.ReplaceAll(s, r, "")
	}
	if s == "" {
		return 0, ErrInvalid
	}
	// Accept either '.' or ',' as decimal separator (but not both).
	if strings.Contains(s, ",") {
		if strings.Contains(s, ".") {
			return 0, ErrInvalid
		}
		s = strings.ReplaceAll(s, ",", ".")
	}
	s = strings.TrimSuffix(s, ".-") // Swiss notation "10.-"

	intPart, frac, hasFrac := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	if hasFrac && (len(frac) == 0 || len(frac) > 2) {
		return 0, ErrInvalid
	}
	for _, c := range intPart + frac {
		if c < '0' || c > '9' {
			return 0, ErrInvalid
		}
	}
	if len(intPart) > 12 {
		return 0, ErrOutOfRange
	}
	units, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	var cents int64
	if hasFrac {
		if len(frac) == 1 {
			frac += "0"
		}
		cents, _ = strconv.ParseInt(frac, 10, 64)
	}
	return Amount(units*100 + cents), nil
}

// Format formats an amount without currency using the conventions of the locale.
// de-CH: 1’234.50, en: 1,234.50.
func Format(a Amount, locale string) string {
	neg := a < 0
	v := int64(a)
	var u uint64
	if neg {
		u = uint64(-(v + 1)) + 1
	} else {
		u = uint64(v)
	}
	units := u / 100
	cents := u % 100
	sep := ","
	if locale == "de-CH" || locale == "" {
		sep = "’"
	}
	digits := strconv.FormatUint(units, 10)
	var b strings.Builder
	if neg {
		b.WriteString("−")
	}
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(c)
	}
	fmt.Fprintf(&b, ".%02d", cents)
	return b.String()
}

// FormatInput formats an amount for an input field ("12.50").
func FormatInput(a Amount) string {
	if a < 0 {
		a = -a
	}
	return fmt.Sprintf("%d.%02d", int64(a)/100, int64(a)%100)
}
