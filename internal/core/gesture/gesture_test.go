package gesture

import (
	"fmt"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/input"
)

// step is one action: an edge at a time, or a Fire at a time.
type step struct {
	at   int64
	edge *input.Edge
}

func down(b input.Button, at int64) step { return step{at, &input.Edge{Button: b, Down: true}} }
func up(b input.Button, at int64) step   { return step{at, &input.Edge{Button: b}} }
func fire(at int64) step                 { return step{at: at} }

func run(m *Machine, steps ...step) string {
	var out []string
	for _, s := range steps {
		var evs []input.Event
		if s.edge != nil {
			evs = m.Feed(*s.edge, s.at)
		} else {
			evs = m.Fire(s.at)
		}
		for _, e := range evs {
			out = append(out, fmt.Sprintf("%d:%v-%v", s.at, e.Button, e.Kind))
		}
	}
	return strings.Join(out, " ")
}

func TestGestures(t *testing.T) {
	L, S, R := input.Left, input.Select, input.Right
	cases := []struct {
		name  string
		steps []step
		want  string
	}{
		{"tap", []step{down(S, 0), up(S, 599)}, "599:select-tap"},
		{"select press is silent", []step{down(S, 0), fire(500)}, ""},
		{"long press then release", []step{down(S, 0), fire(599), fire(600), up(S, 900)}, "600:select-long-press"},
		{"release at exactly 600 is long", []step{down(S, 0), up(S, 600)}, "600:select-long-press"},
		{"left press and release", []step{down(L, 10), up(L, 100)}, "10:left-press 100:left-release"},
		{"repeat timing", []step{down(R, 0), fire(399), fire(400), fire(549), fire(550), fire(1000), up(R, 1001)},
			"0:right-press 400:right-repeat 550:right-repeat 1000:right-repeat 1000:right-repeat 1000:right-repeat 1001:right-release"},
		{"two buttons at once", []step{down(L, 0), down(R, 100), fire(500), up(L, 501), fire(650), up(R, 700)},
			"0:left-press 100:right-press 500:left-repeat 500:right-repeat 501:left-release 650:right-repeat 700:right-release"},
		{"release without press", []step{up(L, 5), up(S, 6)}, ""},
		{"duplicate press ignored", []step{down(L, 0), down(L, 50), up(L, 60)}, "0:left-press 60:left-release"},
		{"late edge sees due events first", []step{down(L, 0), up(L, 420)}, "0:left-press 420:left-repeat 420:left-release"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var m Machine
			if got := run(&m, c.steps...); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestResetMidPress(t *testing.T) {
	var m Machine
	got := run(&m, down(input.Select, 0), down(input.Left, 0))
	m.Reset()
	if _, ok := m.NextDeadline(); ok {
		t.Error("deadline after Reset")
	}
	got += "|" + run(&m, fire(2000), up(input.Select, 2001), up(input.Left, 2002))
	if got != "0:left-press|" {
		t.Errorf("got %q", got)
	}
}

func TestNextDeadline(t *testing.T) {
	var m Machine
	if _, ok := m.NextDeadline(); ok {
		t.Fatal("deadline when idle")
	}
	m.Feed(input.Edge{Button: input.Select, Down: true}, 100)
	m.Feed(input.Edge{Button: input.Left, Down: true}, 300)
	if d, _ := m.NextDeadline(); d != 700 {
		t.Errorf("deadline = %d, want 700", d)
	}
	m.Fire(700)
	if d, _ := m.NextDeadline(); d != 850 {
		t.Errorf("deadline = %d, want 850 (left repeat)", d)
	}
}
