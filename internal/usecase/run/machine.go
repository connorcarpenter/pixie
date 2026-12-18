// Package run runs pixie's apps on a clock (spec §6, §7). Machine is the
// loop's logic with no IO and no goroutines: the driver (Loop) feeds it
// events and the time in milliseconds, and sends what it returns.
package run

import (
	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/gesture"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

// Timing (spec §6.6, §6.7, §7.2).
const (
	StallAfterMs = 250  // a frame waiting this long pauses ticks
	HintMs       = 2000 // "hold OK = back" before an app's first launch
	LostAfterMs  = 5000 // frame pushes failing this long end the run
	wallEveryMs  = 1000
	catchUpMs    = 1000 // ticks later than this are skipped
)

// Hint lines, one per half of HintMs.
var hintLines = [2]string{"HOLD OK", "TO EXIT"}

var hintColor = frame.RGB(255, 200, 0)

// Out is what the driver must do after a call into the Machine.
type Out struct {
	Frame  *frame.Frame // a changed frame to show, or nil
	Sounds []string
	Stores []appkit.Store
	Logs   []string
}

// Config is what a Machine needs.
type Config struct {
	Apps *appkit.Registry
	// Seed gives each launch its seed.
	Seed func() uint64
	// Saved returns the config's data, read at each launch.
	Saved func() map[string]string
	// Wall converts the driver's milliseconds to the clock's local time.
	Wall func(ms int64) appkit.WallTime
}

type running struct {
	info appkit.Info
	app  appkit.App
	n    int // next tick number
}

// Machine is the app runtime's state.
type Machine struct {
	cfg    Config
	now    int64
	gest   gesture.Machine
	stack  []*running
	hinted map[string]bool

	hintAt   int64 // when the hint started; -1 if none
	hintHalf bool  // the hint shows its second line
	nextTick int64
	nextWall int64

	stallAt  int64 // -1 if no frame is waiting
	stalled  bool
	failFrom int64 // -1 if frame pushes are working

	last frame.Frame
	sent bool
	out  Out
	done bool
	lost bool
}

// NewMachine starts the Desktop (the registry's first app) at time now,
// and on top of it the app start if it is not empty.
func NewMachine(cfg Config, now int64, start string) *Machine {
	m := &Machine{cfg: cfg, now: now, hinted: map[string]bool{}, hintAt: -1, stallAt: -1, failFrom: -1}
	m.push(cfg.Apps.All()[0])
	if start != "" && start != m.stack[0].info.ID {
		m.effects([]appkit.Effect{appkit.Launch{ID: start}})
	}
	m.render()
	return m
}

// Done reports that the user quit from the Desktop.
func (m *Machine) Done() bool { return m.done }

// Lost reports that frame pushes failed for LostAfterMs.
func (m *Machine) Lost() bool { return m.lost }

// Top returns the ID of the app showing.
func (m *Machine) Top() string { return m.top().info.ID }

// Take returns and clears the pending output.
func (m *Machine) Take() Out {
	out := m.out
	m.out = Out{}
	return out
}

// Edge applies a raw button edge.
func (m *Machine) Edge(e input.Edge, now int64) {
	m.Advance(now)
	m.events(m.gest.Feed(e, now))
	m.render()
}

// ResetInput forgets held buttons after lost edges.
func (m *Machine) ResetInput() { m.gest.Reset() }

// FrameWaiting is the sender's report that a frame is queued.
func (m *Machine) FrameWaiting(now int64) {
	m.Advance(now)
	if m.stallAt < 0 && !m.stalled {
		m.stallAt = now + StallAfterMs
	}
}

// FrameDone is the sender's report that the last queued frame was sent,
// or failed with err.
func (m *Machine) FrameDone(now int64, err error) {
	m.Advance(now)
	m.stallAt, m.stalled = -1, false
	switch {
	case err == nil:
		m.failFrom = -1
	case m.failFrom < 0:
		m.failFrom = now
		m.out.Logs = append(m.out.Logs, "frame push failed: "+err.Error())
	}
	m.Advance(now)
}

// Sensors delivers a sensor read to a non-deterministic app.
func (m *Machine) Sensors(s appkit.Sensors, now int64) {
	m.Advance(now)
	if r := m.top(); !r.info.Deterministic && m.hintAt < 0 {
		m.deliver(s)
		m.render()
	}
}

// Advance handles every deadline up to now.
func (m *Machine) Advance(now int64) {
	if now > m.now {
		m.now = now
	}
	for !m.done && !m.lost {
		at, ok := m.due()
		if !ok || at > m.now {
			break
		}
		m.fire(at)
	}
	m.render()
}

// NextDeadline returns when Advance next has work, if ever.
func (m *Machine) NextDeadline() (int64, bool) {
	if m.done || m.lost {
		return 0, false
	}
	return m.due()
}

// due returns the earliest deadline.
func (m *Machine) due() (int64, bool) {
	at, ok := m.gest.NextDeadline()
	take := func(t int64) {
		if !ok || t < at {
			at, ok = t, true
		}
	}
	if m.stallAt >= 0 {
		take(m.stallAt)
	}
	if m.failFrom >= 0 {
		take(m.failFrom + LostAfterMs)
	}
	if m.hintAt >= 0 {
		if !m.hintHalf {
			take(m.hintAt + HintMs/2)
		}
		take(m.hintAt + HintMs)
		return at, ok
	}
	take(m.nextTick)
	if !m.top().info.Deterministic {
		take(m.nextWall)
	}
	return at, ok
}

// fire handles the deadline at, which is due.
func (m *Machine) fire(at int64) {
	if g, ok := m.gest.NextDeadline(); ok && g == at {
		m.events(m.gest.Fire(at))
		return
	}
	switch {
	case m.stallAt >= 0 && m.stallAt == at:
		m.stallAt, m.stalled = -1, true
	case m.failFrom >= 0 && m.failFrom+LostAfterMs == at:
		m.lost = true
	case m.hintAt >= 0 && at == m.hintAt+HintMs:
		m.hintAt = -1
		m.begin(m.top())
	case m.hintAt >= 0:
		m.hintHalf = true
	case !m.top().info.Deterministic && at == m.nextWall && at != m.nextTick:
		m.deliver(m.cfg.Wall(at))
		m.nextWall = at + wallEveryMs
	default: // tick
		r := m.top()
		if !m.stalled {
			m.deliver(appkit.Tick{N: r.n})
			r.n++
		}
		if m.top() != r || m.hintAt >= 0 {
			return // the tick launched or exited: that set the schedule
		}
		m.nextTick = at + int64(period(r.app))
		if m.now-m.nextTick >= catchUpMs {
			m.nextTick = m.now // far behind (e.g. a suspend): skip, don't burst
		}
	}
}

func period(a appkit.App) int { return max(appkit.MinTickMs, a.TickEvery()) }

func (m *Machine) top() *running { return m.stack[len(m.stack)-1] }

// events applies gesture events: LongPress is the runtime's; the rest go to
// the app, stamped with its tick, unless the hint is showing.
func (m *Machine) events(evs []input.Event) {
	for _, ev := range evs {
		if m.done || m.hintAt >= 0 {
			return
		}
		if ev.Kind == input.LongPress {
			if len(m.stack) > 1 {
				m.backToDesktop()
			}
			continue
		}
		ev.Player, ev.T = 0, m.top().n
		m.deliver(appkit.Input{Event: ev})
	}
}

// deliver sends msg to the top app and runs its effects.
func (m *Machine) deliver(msg appkit.Msg) {
	m.effects(m.top().app.Update(msg))
}

func (m *Machine) effects(fx []appkit.Effect) {
	from := m.top()
	for _, e := range fx {
		switch e := e.(type) {
		case appkit.PlaySound:
			m.out.Sounds = append(m.out.Sounds, e.RTTTL)
		case appkit.Log:
			m.out.Logs = append(m.out.Logs, from.info.ID+": "+e.Text)
		case appkit.Store:
			if len(e.Key) <= len(from.info.SavedPrefix()) || e.Key[:len(from.info.SavedPrefix())] != from.info.SavedPrefix() {
				m.out.Logs = append(m.out.Logs, from.info.ID+": refused to store "+e.Key)
				continue
			}
			m.out.Stores = append(m.out.Stores, e)
		case appkit.Launch:
			in, ok := m.cfg.Apps.Get(e.ID)
			if !ok || e.ID == m.stack[0].info.ID {
				m.out.Logs = append(m.out.Logs, from.info.ID+": cannot launch "+e.ID)
				continue
			}
			m.push(in)
		case appkit.Exit:
			if len(m.stack) == 1 {
				m.done = true
				return
			}
			m.pop()
		}
	}
}

// push launches in; the first launch of an app in a session shows the hint
// first.
func (m *Machine) push(in appkit.Info) {
	saved := map[string]string{}
	for k, v := range m.cfg.Saved() {
		if len(k) > len(in.SavedPrefix()) && k[:len(in.SavedPrefix())] == in.SavedPrefix() {
			saved[k] = v
		}
	}
	r := &running{info: in, app: in.New(m.cfg.Seed(), saved)}
	m.stack = append(m.stack, r)
	m.gest.Reset()
	if len(m.stack) > 1 && !m.hinted[in.ID] {
		m.hinted[in.ID] = true
		m.hintAt, m.hintHalf = m.now, false
		return
	}
	m.begin(r)
}

// begin starts r's ticks from 0 and runs Init.
func (m *Machine) begin(r *running) {
	r.n = 0
	m.effects(r.app.Init())
	if m.top() != r || m.done {
		return // Init launched or exited
	}
	m.nextTick = m.now + int64(period(r.app))
	if !r.info.Deterministic {
		m.deliver(m.cfg.Wall(m.now))
		m.nextWall = (m.now/wallEveryMs + 1) * wallEveryMs
	}
}

// pop ends the top app and resumes the one below.
func (m *Machine) pop() {
	m.stack = m.stack[:len(m.stack)-1]
	m.hintAt = -1
	m.resume()
}

func (m *Machine) backToDesktop() {
	m.stack = m.stack[:1]
	m.hintAt = -1
	m.resume()
}

func (m *Machine) resume() {
	m.gest.Reset()
	r := m.top()
	r.n = 0
	m.nextTick = m.now + int64(period(r.app))
	if !r.info.Deterministic {
		m.nextWall = m.now
	}
	m.deliver(appkit.Resumed{})
}

// render draws the top app (or the hint) and queues it if it changed.
func (m *Machine) render() {
	if m.done {
		return
	}
	var f frame.Frame
	if m.hintAt >= 0 {
		line := hintLines[0]
		if m.hintHalf {
			line = hintLines[1]
		}
		f.Text(font.Tiny, line, (frame.W-font.Tiny.Width(line))/2, 1, hintColor)
	} else {
		m.top().app.View(&f)
	}
	if m.sent && f.Equal(&m.last) {
		return
	}
	m.last, m.sent = f, true
	cp := f
	m.out.Frame = &cp
}
