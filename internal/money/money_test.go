package money

import (
	"math"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want Amount
		err  bool
	}{
		{"10", 1000, false},
		{"10.5", 1050, false},
		{"10.50", 1050, false},
		{"10,50", 1050, false},
		{"1'234.50", 123450, false},
		{"1’234.50", 123450, false},
		{"CHF 3.20", 320, false},
		{"10.-", 1000, false},
		{".5", 50, false},
		{"0", 0, false},
		{"", 0, true},
		{"abc", 0, true},
		{"10.505", 0, true},
		{"-5", 0, true},
		{"1,2.3", 0, true},
		{"10.", 0, true},
		{"9999999999999", 0, true},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if (err != nil) != c.err {
			t.Errorf("Parse(%q) err=%v, wantErr=%v", c.in, err, c.err)
			continue
		}
		if !c.err && got != c.want {
			t.Errorf("Parse(%q)=%d want %d", c.in, got, c.want)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		a      Amount
		locale string
		want   string
	}{
		{0, "de-CH", "0.00"},
		{5, "de-CH", "0.05"},
		{1050, "de-CH", "10.50"},
		{123456789, "de-CH", "1’234’567.89"},
		{123456789, "en", "1,234,567.89"},
		{-1050, "en", "−10.50"},
		{Amount(math.MinInt64), "en", "−92,233,720,368,547,758.08"},
	}
	for _, c := range cases {
		if got := Format(c.a, c.locale); got != c.want {
			t.Errorf("Format(%d,%s)=%q want %q", c.a, c.locale, got, c.want)
		}
	}
}

func TestArithmeticOverflow(t *testing.T) {
	if _, err := Add(math.MaxInt64, 1); err != ErrOverflow {
		t.Fatal("expected overflow")
	}
	if _, err := Sub(math.MinInt64, 1); err != ErrOverflow {
		t.Fatal("expected overflow")
	}
	if _, err := Sub(0, math.MinInt64); err != ErrOverflow {
		t.Fatal("expected overflow")
	}
	if v, err := Add(100, -30); err != nil || v != 70 {
		t.Fatal(v, err)
	}
}

func TestPercentNeverCreatesMoney(t *testing.T) {
	for a := Amount(0); a < 5000; a += 7 {
		for bp := int64(0); bp <= 10000; bp += 333 {
			p, err := Percent(a, bp)
			if err != nil {
				t.Fatal(err)
			}
			if p < 0 || p > a {
				t.Fatalf("Percent(%d,%d)=%d out of bounds", a, bp, p)
			}
		}
	}
	if p, _ := Percent(1000, 3333); p != 333 {
		t.Fatalf("got %d", p)
	}
	if _, err := Percent(10, 10001); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidate(t *testing.T) {
	if ValidateTransaction(0) == nil || ValidateTransaction(-1) == nil || ValidateTransaction(MaxTransaction+1) == nil {
		t.Fatal("expected validation errors")
	}
	if ValidateTransaction(1) != nil || ValidateTransaction(MaxTransaction) != nil {
		t.Fatal("expected valid")
	}
	if ValidateCurrency("EUR") == nil || ValidateCurrency(CHF) != nil {
		t.Fatal("currency validation")
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"10.50", "1'000", "abc", "0.01", "99999999999.99"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		a, err := Parse(s)
		if err != nil {
			return
		}
		if a < 0 {
			t.Fatalf("negative parse result %d for %q", a, s)
		}
		back, err := Parse(FormatInput(a))
		if err != nil || back != a {
			t.Fatalf("round trip failed for %q: %d -> %q -> %d (%v)", s, a, FormatInput(a), back, err)
		}
	})
}
