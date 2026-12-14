package savings

import (
	"math/rand/v2"
	"testing"

	"github.com/pblumer/sackgeld/internal/money"
)

func TestComputeAllocationsExample(t *testing.T) {
	// Weekly CHF 10: CHF 4 to bicycle, CHF 2 to game, CHF 4 stays free.
	got := ComputeAllocations(1000, []AllocationInput{
		{Value: 400, Remaining: 50000},
		{Value: 200, Remaining: 50000},
	})
	if got[0] != 400 || got[1] != 200 {
		t.Fatalf("got %v", got)
	}
}

func TestComputeAllocationsCases(t *testing.T) {
	cases := []struct {
		name     string
		incoming money.Amount
		rules    []AllocationInput
		want     []money.Amount
	}{
		{"percent rounds down", 1001, []AllocationInput{{Percent: true, Value: 3333, Remaining: 1e6}}, []money.Amount{333}},
		{"stops at target", 1000, []AllocationInput{{Value: 400, Remaining: 150}}, []money.Amount{150}},
		{"reached goal gets nothing", 1000, []AllocationInput{{Value: 400, Remaining: 0}}, []money.Amount{0}},
		{"never exceeds incoming", 500, []AllocationInput{{Value: 400, Remaining: 1e6}, {Value: 400, Remaining: 1e6}}, []money.Amount{400, 100}},
		{"priority order respected", 500, []AllocationInput{{Value: 500, Remaining: 1e6}, {Value: 100, Remaining: 1e6}}, []money.Amount{500, 0}},
		{"100 percent", 777, []AllocationInput{{Percent: true, Value: 10000, Remaining: 1e6}}, []money.Amount{777}},
		{"zero incoming", 0, []AllocationInput{{Value: 400, Remaining: 1e6}}, []money.Amount{0}},
	}
	for _, c := range cases {
		got := ComputeAllocations(c.incoming, c.rules)
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %v want %v", c.name, got, c.want)
				break
			}
		}
	}
}

// Property: allocations never create money and never exceed goal needs.
func TestComputeAllocationsProperty(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 20000; i++ {
		incoming := money.Amount(r.IntN(100000))
		n := r.IntN(6)
		rules := make([]AllocationInput, n)
		for j := range rules {
			rules[j] = AllocationInput{Percent: r.IntN(2) == 0, Value: int64(r.IntN(12000)) - 500, Remaining: money.Amount(r.IntN(50000)) - 1000}
		}
		got := ComputeAllocations(incoming, rules)
		var sum money.Amount
		for j, a := range got {
			if a < 0 {
				t.Fatalf("negative allocation %v", got)
			}
			if a > max(rules[j].Remaining, 0) {
				t.Fatalf("allocation exceeds goal need: %v %v", got, rules)
			}
			sum += a
		}
		if sum > incoming {
			t.Fatalf("allocations %v exceed incoming %d", got, incoming)
		}
	}
}

func TestForecast(t *testing.T) {
	// "You have saved CHF 35.00 of CHF 120.00. You save CHF 5.00 per week. 17 weeks."
	f := ComputeForecast(3500, 12000, 500, "planned")
	if f.Remaining != 8500 || f.Weeks != 17 || f.PercentDone != 29 || f.Reached {
		t.Fatalf("%+v", f)
	}
	f = ComputeForecast(3500, 12000, 0, "planned")
	if f.Weeks != -1 || f.Basis != "none" {
		t.Fatalf("%+v", f)
	}
	f = ComputeForecast(13000, 12000, 500, "planned")
	if !f.Reached || f.PercentDone != 100 || f.Remaining != 0 {
		t.Fatalf("%+v", f)
	}
}

func TestWeeklyEquivalent(t *testing.T) {
	if WeeklyEquivalent(1000, "weekly") != 1000 || WeeklyEquivalent(1000, "biweekly") != 500 || WeeklyEquivalent(5200, "monthly") != 1200 {
		t.Fatal("weekly equivalent")
	}
}

func TestSimulate(t *testing.T) {
	s := Simulate(12000, 3500, 1000, 500, 0)
	if s.Weeks != 17 || s.WeeklyFree != 500 || !s.Feasible {
		t.Fatalf("%+v", s)
	}
	s = Simulate(12000, 0, 1000, 0, 2500) // 25 % of CHF 10
	if s.WeeklySaving != 250 || s.Weeks != 48 || s.WeeklyFree != 750 {
		t.Fatalf("%+v", s)
	}
	s = Simulate(12000, 0, 1000, 0, 0)
	if s.Feasible || s.Weeks != -1 {
		t.Fatalf("%+v", s)
	}
}
