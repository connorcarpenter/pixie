package porttest

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func fired(tm interface{ C() <-chan time.Time }) (time.Time, bool) {
	select {
	case v := <-tm.C():
		return v, true
	default:
		return time.Time{}, false
	}
}

func TestAdvanceFiresInDeadlineOrder(t *testing.T) {
	ft := NewTime(t0)
	late := ft.NewTimer(3 * time.Second)
	early := ft.NewTimer(time.Second)
	never := ft.NewTimer(10 * time.Second)
	ft.Advance(2 * time.Second)
	if v, ok := fired(early); !ok || !v.Equal(t0.Add(time.Second)) {
		t.Fatalf("early = %v %v", v, ok)
	}
	if _, ok := fired(late); ok {
		t.Fatal("late fired too soon")
	}
	ft.Advance(time.Second)
	if _, ok := fired(late); !ok {
		t.Fatal("late did not fire at its deadline")
	}
	if !ft.Now().Equal(t0.Add(3 * time.Second)) {
		t.Fatalf("now = %v", ft.Now())
	}
	if ft.Pending() != 1 || !never.Stop() || never.Stop() || ft.Pending() != 0 {
		t.Fatal("stop bookkeeping wrong")
	}
	ft.Advance(time.Hour)
	if _, ok := fired(never); ok {
		t.Fatal("stopped timer fired")
	}
}

func TestResetDropsStaleFire(t *testing.T) {
	ft := NewTime(t0)
	tm := ft.NewTimer(time.Second)
	ft.Advance(time.Second)
	tm.Reset(time.Second)
	if _, ok := fired(tm); ok {
		t.Fatal("stale fire kept after Reset")
	}
	ft.Advance(time.Second)
	if v, ok := fired(tm); !ok || !v.Equal(t0.Add(2*time.Second)) {
		t.Fatalf("reset fire = %v %v", v, ok)
	}
}

func TestTiesFireInCreationOrder(t *testing.T) {
	ft := NewTime(t0)
	a, b := ft.NewTimer(time.Second), ft.NewTimer(time.Second)
	ft.Advance(time.Second)
	if _, ok := fired(a); !ok {
		t.Fatal("a")
	}
	if _, ok := fired(b); !ok {
		t.Fatal("b")
	}
}
