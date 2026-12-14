package requests

import "testing"

func TestTransitions(t *testing.T) {
	allowed := [][2]Status{
		{Pending, Approved}, {Pending, Rejected}, {Pending, Cancelled}, {Pending, Expired},
		{Approved, Executed}, {Approved, Rejected}, {Approved, Cancelled}, {Approved, Expired},
	}
	for _, a := range allowed {
		if !CanTransition(a[0], a[1]) {
			t.Errorf("%s -> %s should be allowed", a[0], a[1])
		}
	}
	denied := [][2]Status{
		{Pending, Executed}, {Executed, Executed}, {Executed, Cancelled}, {Rejected, Approved},
		{Cancelled, Approved}, {Expired, Approved}, {Expired, Executed}, {Rejected, Executed}, {Pending, Pending},
	}
	for _, d := range denied {
		if CanTransition(d[0], d[1]) {
			t.Errorf("%s -> %s should be denied", d[0], d[1])
		}
	}
	if !Pending.Open() || !Approved.Open() || Executed.Open() || Expired.Open() {
		t.Fatal("Open")
	}
}
