package desktop

import (
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

type nop struct{}

func (nop) TickEvery() int                    { return 200 }
func (nop) Init() []appkit.Effect             { return nil }
func (nop) Update(appkit.Msg) []appkit.Effect { return nil }
func (nop) View(*frame.Frame)                 {}

var dot = appkit.MustPix("size 8x8\npalette r #FF0000\nframe 100ms\nr.......\n........\n........\n........\n........\n........\n........\n........\n")

func app(id, name string) appkit.Info {
	return appkit.Info{ID: id, Name: name, Icon: dot, Deterministic: true,
		New: func(uint64, map[string]string) appkit.App { return nop{} }}
}

func newDesktop(names ...string) *Desktop {
	infos := []appkit.Info{app(ID, "Desktop")}
	for _, n := range names {
		infos = append(infos, app(strings.ToLower(n), n))
	}
	d := Info(infos).New(1, nil).(*Desktop)
	d.Init()
	return d
}

func ev(k input.Kind, b input.Button) appkit.Msg {
	return appkit.Input{Event: input.Event{Kind: k, Button: b}}
}

func TestNavigationWrapsAndSkipsItself(t *testing.T) {
	d := newDesktop("Snake", "Clock")
	var got []string
	for i := 0; i < 4; i++ {
		got = append(got, d.Selected())
		d.Update(ev(input.Press, input.Right))
	}
	if strings.Join(got, ",") != "Snake,Clock,Quit,Snake" {
		t.Errorf("right: %v", got)
	}
	d.Update(ev(input.Press, input.Left))
	d.Update(ev(input.Repeat, input.Left))
	if d.Selected() != "Quit" {
		t.Errorf("left+repeat: %s", d.Selected())
	}
	d.Update(ev(input.Release, input.Left))
	if d.Selected() != "Quit" {
		t.Error("release moved")
	}
}

func TestTapLaunchesOrQuits(t *testing.T) {
	d := newDesktop("Snake")
	tap := ev(input.Tap, input.Select)
	if fx := d.Update(tap); len(fx) != 1 || fx[0] != (appkit.Launch{ID: "snake"}) {
		t.Errorf("launch: %v", fx)
	}
	d.Update(ev(input.Press, input.Right))
	if fx := d.Update(tap); len(fx) != 1 || fx[0] != (appkit.Exit{}) {
		t.Errorf("quit: %v", fx)
	}
}

func TestViewIconAndName(t *testing.T) {
	d := newDesktop("Snake")
	var f frame.Frame
	d.View(&f)
	want := "" +
		"#..............................." +
		"................................" +
		"..........##.##...#..#.#.###...." +
		".........#...#.#.#.#.#.#.#......" +
		"..........#..#.#.###.##..##....." +
		"...........#.#.#.#.#.#.#.#......" +
		".........##..#.#.#.#.#.#.###...." +
		"................................"
	if got := strings.ReplaceAll(f.Art(nil), "\n", ""); got != want {
		t.Errorf("view:\n%s", f.Art(nil))
	}
}

func TestLongNamesScroll(t *testing.T) {
	if scroll(20, 5000) != 0 {
		t.Error("short name scrolled")
	}
	w := labelW + 4
	for ms, want := range map[int]int{0: 0, pauseMs: 0, pauseMs + TickMs: 1, pauseMs + 10*TickMs: 4,
		2*pauseMs + 4*TickMs: 0} {
		if got := scroll(w, ms); got != want {
			t.Errorf("scroll(%d ms) = %d, want %d", ms, got, want)
		}
	}
	d := newDesktop("Pinball Wizard")
	var a, b frame.Frame
	d.View(&a)
	for i := 0; i < 12; i++ {
		d.Update(appkit.Tick{N: i})
	}
	d.View(&b)
	if a.Equal(&b) {
		t.Error("long name did not move")
	}
	for x := 0; x < labelX; x++ {
		for y := 1; y < frame.H; y++ {
			if b.At(x, y) != frame.Black {
				t.Fatalf("text drawn under the icon at %d,%d", x, y)
			}
		}
	}
}

func TestDoorIsQuitIcon(t *testing.T) {
	d := newDesktop()
	if d.Selected() != "Quit" || d.entries[0].icon.W != 8 {
		t.Error("no Quit door")
	}
}

func TestDeterminism(t *testing.T) {
	run := func(seed uint64) string {
		d := Info([]appkit.Info{app("a", "Alpha"), app("b", "Bravo Charlie")}).New(seed, nil)
		var out strings.Builder
		for i := 0; i < 200; i++ {
			if i%7 == 0 {
				d.Update(ev(input.Press, input.Right))
			}
			d.Update(appkit.Tick{N: i})
			var f frame.Frame
			d.View(&f)
			out.WriteString(f.Art(nil))
		}
		return out.String()
	}
	// The Desktop takes no randomness: any seed gives the same frames.
	if run(1) != run(1) || run(1) != run(2) {
		t.Error("frames differ")
	}
}
