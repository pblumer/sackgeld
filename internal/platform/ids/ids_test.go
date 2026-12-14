package ids

import "testing"

func TestNewUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 10000; i++ {
		s := String(New())
		if seen[s] {
			t.Fatal("duplicate")
		}
		seen[s] = true
		if s[14] != '7' {
			t.Fatalf("not v7: %s", s)
		}
		p, ok := Parse(s)
		if !ok || String(p) != s {
			t.Fatal("round trip")
		}
	}
	if _, ok := Parse("not-a-uuid"); ok {
		t.Fatal("parsed garbage")
	}
	if len(Token(32)) != 43 {
		t.Fatal("token length")
	}
}
