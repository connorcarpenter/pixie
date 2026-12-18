package run

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

type display struct {
	mu     sync.Mutex
	frames []frame.Frame
	status chan port.FrameStatus
}

func (d *display) Frame(f frame.Frame) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.frames = append(d.frames, f)
}
func (d *display) Status() <-chan port.FrameStatus { return d.status }
func (d *display) Stop()                           {}
func (d *display) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.frames)
}

type keys struct {
	raw    chan input.Edge
	resets chan struct{}
}

func (k keys) Raw() <-chan input.Edge  { return k.raw }
func (k keys) Resets() <-chan struct{} { return k.resets }

type sound struct {
	mu    sync.Mutex
	songs []string
}

func (s *sound) Play(r string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.songs = append(s.songs, r)
}

// quitter plays a sound, stores a score and quits on Select.
type quitter struct{ ticks int }

func (q *quitter) TickEvery() int        { return 200 }
func (q *quitter) Init() []appkit.Effect { return nil }
func (q *quitter) Update(m appkit.Msg) []appkit.Effect {
	switch m := m.(type) {
	case appkit.Tick:
		q.ticks = m.N + 1
	case appkit.Input:
		if m.Kind == input.Tap {
			return []appkit.Effect{appkit.PlaySound{RTTTL: "s"}, appkit.Store{Key: "q.best", Value: "5"}, appkit.Exit{}}
		}
	}
	return nil
}
func (q *quitter) View(f *frame.Frame) { f.Set(q.ticks%frame.W, 0, frame.White) }

type rig struct {
	loop *Loop
	disp *display
	keys keys
	snd  *sound
	cfg  *porttest.Config
	tm   *porttest.Time
	done chan error
	idle chan struct{}
}

func newRig(t *testing.T) *rig {
	reg, err := appkit.NewRegistry(appkit.Info{ID: "q", Name: "Q", Deterministic: true,
		New: func(uint64, map[string]string) appkit.App { return &quitter{} }})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{
		disp: &display{status: make(chan port.FrameStatus)},
		keys: keys{raw: make(chan input.Edge), resets: make(chan struct{})},
		snd:  &sound{},
		cfg:  &porttest.Config{},
		tm:   porttest.NewTime(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)),
		done: make(chan error, 1),
		idle: make(chan struct{}),
	}
	r.loop = &Loop{Apps: reg, Display: r.disp, Input: r.keys, Sound: r.snd, Config: r.cfg,
		Rand: &porttest.Rand{}, Time: r.tm, Log: port.NopLog{}, idle: r.idle}
	return r
}

func (r *rig) start(ctx context.Context) { go func() { r.done <- r.loop.Run(ctx) }() }

// ready waits until the loop is waiting for its next event.
func (r *rig) ready() { <-r.idle }

// advance waits for the loop, then moves fake time by d.
func (r *rig) advance(d time.Duration) {
	r.ready()
	r.tm.Advance(d)
}

func (r *rig) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
		return nil
	}
}

func TestLoopRunsUntilQuit(t *testing.T) {
	r := newRig(t)
	r.start(context.Background())
	r.advance(200 * time.Millisecond)
	r.ready()
	if n := r.disp.count(); n != 2 {
		t.Fatalf("%d frames; want the first and the tick's", n)
	}
	r.keys.raw <- input.Edge{Button: input.Select, Down: true}
	r.ready()
	r.keys.raw <- input.Edge{Button: input.Select}
	if err := r.wait(t); err != nil {
		t.Fatal(err)
	}
	if len(r.snd.songs) != 1 || r.cfg.C.Data["q.best"] != "5" {
		t.Errorf("songs %v data %v", r.snd.songs, r.cfg.C.Data)
	}
}

func TestLoopStopsOnCancel(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.start(ctx)
	r.ready()
	r.keys.resets <- struct{}{}
	r.ready()
	cancel()
	if err := r.wait(t); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestLoopEndsWhenClockIsLost(t *testing.T) {
	r := newRig(t)
	r.start(context.Background())
	r.ready()
	r.disp.status <- port.FrameStatus{Waiting: true}
	r.ready()
	r.disp.status <- port.FrameStatus{Err: errors.New("timeout")}
	for {
		select {
		case err := <-r.done:
			if !errors.Is(err, ErrClockLost) {
				t.Fatalf("err = %v", err)
			}
			if now := r.tm.Now().Sub(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)); now != 5*time.Second {
				t.Errorf("lost after %v", now)
			}
			return
		case <-r.idle:
			r.tm.Advance(time.Second)
		}
	}
}

type wallApp struct{ got chan appkit.WallTime }

func (w *wallApp) TickEvery() int        { return 1000 }
func (w *wallApp) Init() []appkit.Effect { return nil }
func (w *wallApp) Update(m appkit.Msg) []appkit.Effect {
	if t, ok := m.(appkit.WallTime); ok {
		w.got <- t
	}
	return nil
}
func (w *wallApp) View(*frame.Frame) {}

func TestLoopWallTimeUsesClockZone(t *testing.T) {
	r := newRig(t)
	got := make(chan appkit.WallTime, 4)
	home := appkit.Info{ID: "h", Name: "H", Deterministic: true,
		New: func(uint64, map[string]string) appkit.App { return &quitter{} }}
	clock := appkit.Info{ID: "c", Name: "C",
		New: func(uint64, map[string]string) appkit.App { return &wallApp{got: got} }}
	reg, err := appkit.NewRegistry(home, clock)
	if err != nil {
		t.Fatal(err)
	}
	zone, err := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err != nil {
		t.Fatal(err)
	}
	r.loop.Apps, r.loop.Zone, r.loop.Start = reg, zone, "c"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.start(ctx)
	r.advance(HintMs * time.Millisecond)
	if w := <-got; w != (appkit.WallTime{Hour: 5, Minute: 0, Second: 2}) {
		t.Errorf("wall %+v (12:00:02 UTC is 05:00:02 MST)", w)
	}
}
