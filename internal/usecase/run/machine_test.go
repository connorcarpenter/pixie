package run

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

// rec is a fake app that records what it gets.
type rec struct {
	id    string
	log   *[]string
	every *int
	on    func(appkit.Msg) []appkit.Effect
	saved map[string]string
	seed  uint64
}

func (r *rec) TickEvery() int { return *r.every }
func (r *rec) Init() []appkit.Effect {
	*r.log = append(*r.log, r.id+" init")
	return nil
}
func (r *rec) Update(msg appkit.Msg) []appkit.Effect {
	*r.log = append(*r.log, r.id+" "+describe(msg))
	if r.on != nil {
		return r.on(msg)
	}
	return nil
}
func (r *rec) View(f *frame.Frame) { f.Set(len(*r.log)%frame.W, 0, frame.White) }

func describe(msg appkit.Msg) string {
	switch m := msg.(type) {
	case appkit.Tick:
		return fmt.Sprintf("tick %d", m.N)
	case appkit.Input:
		return fmt.Sprintf("%v %v T%d", m.Kind, m.Button, m.T)
	case appkit.Resumed:
		return "resumed"
	case appkit.WallTime:
		return fmt.Sprintf("wall %d:%02d:%02d", m.Hour, m.Minute, m.Second)
	case appkit.Sensors:
		return fmt.Sprintf("lux %d", m.Lux)
	}
	return "?"
}

type world struct {
	t      *testing.T
	m      *Machine
	now    int64
	log    []string
	every  map[string]*int
	on     map[string]func(appkit.Msg) []appkit.Effect
	apps   map[string]*rec
	saved  map[string]string
	seeds  uint64
	frames int
	out    Out
}

func newWorld(t *testing.T, start string) *world {
	w := &world{t: t, every: map[string]*int{}, on: map[string]func(appkit.Msg) []appkit.Effect{},
		apps: map[string]*rec{}, saved: map[string]string{"a.best": "7", "home.x": "1", "ab.y": "2"}}
	info := func(id string, det bool) appkit.Info {
		every := 200
		w.every[id] = &every
		return appkit.Info{ID: id, Name: id, Deterministic: det, New: func(seed uint64, saved map[string]string) appkit.App {
			r := &rec{id: id, log: &w.log, every: w.every[id], on: func(m appkit.Msg) []appkit.Effect {
				if f := w.on[id]; f != nil {
					return f(m)
				}
				return nil
			}, saved: saved, seed: seed}
			w.apps[id] = r
			return r
		}}
	}
	reg, err := appkit.NewRegistry(info("home", true), info("a", true), info("c", false))
	if err != nil {
		t.Fatal(err)
	}
	w.m = NewMachine(Config{
		Apps:  reg,
		Seed:  func() uint64 { w.seeds++; return w.seeds },
		Saved: func() map[string]string { return w.saved },
		Wall: func(ms int64) appkit.WallTime {
			s := int(ms / 1000)
			return appkit.WallTime{Hour: 9, Minute: 41 + s/60, Second: s % 60}
		},
	}, 0, start)
	w.take()
	return w
}

func (w *world) take() {
	o := w.m.Take()
	if o.Frame != nil {
		w.frames++
		w.out.Frame = o.Frame
	}
	w.out.Sounds = append(w.out.Sounds, o.Sounds...)
	w.out.Stores = append(w.out.Stores, o.Stores...)
	w.out.Logs = append(w.out.Logs, o.Logs...)
}

// to advances time to ms, deadline by deadline as the driver does.
func (w *world) to(ms int64) {
	for {
		at, ok := w.m.NextDeadline()
		if !ok || at > ms {
			break
		}
		w.m.Advance(at)
		w.take()
	}
	w.now = ms
	w.m.Advance(ms)
	w.take()
}

func (w *world) edge(b input.Button, down bool) {
	w.m.Edge(input.Edge{Button: b, Down: down}, w.now)
	w.take()
}

// tap presses and releases Select now.
func (w *world) tap() { w.edge(input.Select, true); w.edge(input.Select, false) }

func (w *world) press(b input.Button) { w.edge(b, true); w.edge(b, false) }

// expect checks the log since the last check.
func (w *world) expect(want ...string) {
	w.t.Helper()
	if got := strings.Join(w.log, " | "); got != strings.Join(want, " | ") {
		w.t.Errorf("log:\n got %s\nwant %s", got, strings.Join(want, " | "))
	}
	w.log = nil
}

func launch(id string) func(appkit.Msg) []appkit.Effect {
	return func(m appkit.Msg) []appkit.Effect {
		if in, ok := m.(appkit.Input); ok && in.Kind == input.Tap {
			return []appkit.Effect{appkit.Launch{ID: id}}
		}
		return nil
	}
}

func TestDesktopTicksFromZeroAndStampsInput(t *testing.T) {
	w := newWorld(t, "")
	if w.frames != 1 || w.m.Top() != "home" {
		t.Fatalf("frames %d top %s", w.frames, w.m.Top())
	}
	w.to(400)
	w.press(input.Right)
	w.to(600)
	w.expect("home init", "home tick 0", "home tick 1", "home press right T2", "home release right T2", "home tick 2")
}

func TestFirstLaunchShowsHintAndDiscardsInput(t *testing.T) {
	w := newWorld(t, "")
	w.on["home"] = launch("a")
	w.to(100)
	w.tap()
	if w.m.Top() != "a" || w.out.Frame == nil || w.apps["a"].saved["a.best"] != "7" || len(w.apps["a"].saved) != 1 {
		t.Fatalf("top %s saved %v", w.m.Top(), w.apps["a"].saved)
	}
	hint1 := *w.out.Frame
	w.expect("home init", "home tap select T0")
	w.press(input.Left) // discarded
	w.to(1100)
	if w.out.Frame == nil || w.out.Frame.Equal(&hint1) {
		t.Error("hint did not change to its second line")
	}
	w.to(2099)
	w.expect()
	w.to(2100)
	w.expect("a init")
	w.to(2300)
	w.press(input.Right)
	w.expect("a tick 0", "a press right T1", "a release right T1")

	// Back to the Desktop by Exit; the second launch has no hint.
	w.on["a"] = func(m appkit.Msg) []appkit.Effect {
		if _, ok := m.(appkit.Input); ok {
			return []appkit.Effect{appkit.Exit{}}
		}
		return nil
	}
	w.press(input.Left)
	w.expect("a press left T1", "home resumed")
	w.to(2500)
	w.tap()
	w.expect("home tick 0", "home tap select T1", "a init")
	if w.apps["a"].seed == 1 {
		t.Error("same seed for both launches")
	}
}

func TestLongPressReturnsToDesktop(t *testing.T) {
	w := newWorld(t, "a") // start arg launches a (with the hint)
	w.to(2000)
	w.expect("home init", "a init")
	w.edge(input.Select, true)
	w.to(2600)
	w.expect("a tick 0", "a tick 1", "home resumed")
	w.edge(input.Select, false) // its release is not a Tap
	w.to(2800)
	w.expect("home tick 0")
	// On the Desktop a long press does nothing.
	w.edge(input.Select, true)
	w.to(3400)
	w.edge(input.Select, false)
	if w.m.Top() != "home" || w.m.Done() {
		t.Error("long press on the Desktop did something")
	}
}

func TestExitFromDesktopIsDone(t *testing.T) {
	w := newWorld(t, "")
	w.on["home"] = func(appkit.Msg) []appkit.Effect { return []appkit.Effect{appkit.Exit{}} }
	w.to(200)
	if !w.m.Done() {
		t.Fatal("not done")
	}
	if _, ok := w.m.NextDeadline(); ok {
		t.Error("deadline after done")
	}
}

func TestTickEveryClampedAndReRead(t *testing.T) {
	w := newWorld(t, "")
	*w.every["home"] = 10
	w.to(200) // first tick armed at 200
	w.to(325)
	w.expect("home init", "home tick 0", "home tick 1")
	*w.every["home"] = 1000
	w.to(450)
	w.expect("home tick 2")
	w.to(1449)
	w.expect()
	w.to(1450)
	w.expect("home tick 3")
}

func TestEffects(t *testing.T) {
	w := newWorld(t, "")
	w.on["home"] = func(m appkit.Msg) []appkit.Effect {
		if _, ok := m.(appkit.Tick); ok {
			return []appkit.Effect{appkit.PlaySound{RTTTL: "x:d=4,o=5,b=100:c"}, appkit.Store{Key: "home.best", Value: "3"},
				appkit.Store{Key: "a.best", Value: "9"}, appkit.Store{Key: "home", Value: "9"}, appkit.Log{Text: "hi"},
				appkit.Launch{ID: "nope"}, appkit.Launch{ID: "home"}}
		}
		return nil
	}
	w.to(200)
	if len(w.out.Sounds) != 1 || len(w.out.Stores) != 1 || w.out.Stores[0].Key != "home.best" {
		t.Errorf("out %+v", w.out)
	}
	logs := strings.Join(w.out.Logs, "\n")
	for _, s := range []string{"home: hi", "refused to store a.best", "refused to store home", "cannot launch nope", "cannot launch home"} {
		if !strings.Contains(logs, s) {
			t.Errorf("no %q in logs:\n%s", s, logs)
		}
	}
}

func TestStallPausesTicksNotInput(t *testing.T) {
	w := newWorld(t, "")
	w.to(100)
	w.m.FrameWaiting(100)
	w.to(349)
	w.expect("home init", "home tick 0")
	w.to(1000) // stalled from 350: ticks at 400, 600, 800, 1000 skipped
	w.press(input.Left)
	w.expect("home press left T1", "home release left T1")
	w.m.FrameDone(1000, nil)
	w.to(1200)
	w.expect("home tick 1")
	// A frame delivered within 250 ms does not stall.
	w.m.FrameWaiting(1250)
	w.m.FrameDone(1400, nil)
	w.to(1400)
	w.expect("home tick 2")
}

func TestPushFailuresFor5sAreLost(t *testing.T) {
	w := newWorld(t, "")
	w.m.FrameDone(100, errors.New("500"))
	w.m.FrameDone(3000, errors.New("500"))
	w.m.FrameDone(4000, nil) // recovered
	w.to(9000)
	if w.m.Lost() {
		t.Fatal("lost after recovering")
	}
	w.m.FrameDone(9000, errors.New("timeout"))
	w.to(13999)
	if w.m.Lost() {
		t.Fatal("lost early")
	}
	w.to(14000)
	if !w.m.Lost() || len(w.out.Logs) != 2 {
		t.Errorf("lost %v logs %v", w.m.Lost(), w.out.Logs)
	}
}

func TestWallTimeAndSensorsOnlyForNonDeterministic(t *testing.T) {
	w := newWorld(t, "")
	w.m.Sensors(appkit.Sensors{Lux: 5}, 50)
	w.to(150)
	w.expect("home init")
	w.on["home"] = launch("c")
	w.tap()
	w.to(2150)
	w.m.Sensors(appkit.Sensors{Lux: 9}, 2150)
	w.to(3000)
	w.expect("home tap select T0", "c init", "c wall 9:41:02", "c lux 9", "c tick 0", "c tick 1", "c tick 2", "c tick 3", "c wall 9:41:03")
}

func TestFarBehindSkipsTicks(t *testing.T) {
	w := newWorld(t, "")
	w.m.Advance(10_000) // one call, as after a suspend
	w.take()
	n := strings.Count(strings.Join(w.log, " "), "tick")
	if n > 10 {
		t.Errorf("%d ticks in a burst", n)
	}
}
