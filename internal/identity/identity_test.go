package identity

import (
	"regexp"
	"strings"
	"testing"
)

func TestRecoveryCodeFormat(t *testing.T) {
	re := regexp.MustCompile(`^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$`)
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		c := newRecoveryCode()
		if !re.MatchString(c) {
			t.Fatalf("bad recovery code format %q", c)
		}
		if seen[c] {
			t.Fatal("duplicate recovery code")
		}
		seen[c] = true
		if NormalizeRecoveryCode(c) != c {
			t.Fatalf("normalize changed a valid code %q", c)
		}
	}
}

func TestNormalizeRecoveryCode(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"abcd-efgh-ijkl-mnop", "ABCD-EFGH-IJKL-MNOP"},
		{" abcd efgh ijkl mnop ", "ABCD-EFGH-IJKL-MNOP"},
		{"ABCDEFGHIJKLMNOP", "ABCD-EFGH-IJKL-MNOP"},
		{"A0CD-EFGH-1JKL-MNO8", "AOCD-EFGH-IJKL-MNOB"}, // confusable digits
		{"ABC", ""},
		{"ABCD-EFGH-IJKL-MNOP-QRST", ""},
	} {
		if got := NormalizeRecoveryCode(tc.in); got != tc.want {
			t.Errorf("NormalizeRecoveryCode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCleanDeviceName(t *testing.T) {
	if got := cleanDeviceName("  "); got == "" {
		t.Fatal("empty device name must get a default")
	}
	long := cleanDeviceName(strings.Repeat("ä", 100))
	if len([]rune(long)) != 60 {
		t.Fatalf("device name not truncated: %d", len(long))
	}
}
