// Package gesture turns raw button edges into input events (spec §6.5).
// Times are int64 milliseconds supplied by the caller; it never reads a clock.
package gesture

import "github.com/connorcarpenter/pixie/internal/core/input"

// Timing constants of spec §6.5, in milliseconds.
const (
	RepeatDelay   = 400 // Left/Right: first Repeat after this long held
	RepeatEvery   = 150 // Left/Right: then one Repeat per this interval
	LongPressTime = 600 // Select: LongPress after this long held
)

type held struct {
	down     bool
	deadline int64 // next Repeat or LongPress time; valid while pending
	pending  bool
}

// Machine is the gesture state machine. The zero value is ready to use.
type Machine struct {
	b [3]held
}

func valid(b input.Button) bool { return b >= input.Left && b <= input.Right }

// Feed applies an edge at time now. Deadlines up to now fire first, so a
// late edge still sees the events that were due before it.
// Duplicate presses and releases without a press are ignored.
func (m *Machine) Feed(e input.Edge, now int64) []input.Event {
	out := m.Fire(now)
	if !valid(e.Button) {
		return out
	}
	h := &m.b[e.Button]
	switch {
	case e.Down && !h.down:
		h.down, h.pending = true, true
		if e.Button == input.Select {
			h.deadline = now + LongPressTime
		} else {
			h.deadline = now + RepeatDelay
			out = append(out, input.Event{Kind: input.Press, Button: e.Button})
		}
	case !e.Down && h.down:
		if e.Button == input.Select {
			// A Select whose LongPress fired is no longer pending.
			if h.pending {
				out = append(out, input.Event{Kind: input.Tap, Button: e.Button})
			}
		} else {
			out = append(out, input.Event{Kind: input.Release, Button: e.Button})
		}
		*h = held{}
	}
	return out
}

// Fire returns the events whose deadlines are at or before now, in time
// order (ties in button order).
func (m *Machine) Fire(now int64) []input.Event {
	var out []input.Event
	for {
		bi, at := -1, int64(0)
		for i := range m.b {
			h := m.b[i]
			if h.down && h.pending && h.deadline <= now && (bi < 0 || h.deadline < at) {
				bi, at = i, h.deadline
			}
		}
		if bi < 0 {
			return out
		}
		h := &m.b[bi]
		btn := input.Button(bi)
		if btn == input.Select {
			out = append(out, input.Event{Kind: input.LongPress, Button: btn})
			h.pending = false
		} else {
			out = append(out, input.Event{Kind: input.Repeat, Button: btn})
			h.deadline += RepeatEvery
		}
	}
}

// NextDeadline returns the earliest pending deadline, if any.
func (m *Machine) NextDeadline() (int64, bool) {
	var at int64
	ok := false
	for _, h := range m.b {
		if h.down && h.pending && (!ok || h.deadline < at) {
			at, ok = h.deadline, true
		}
	}
	return at, ok
}

// Reset forgets every held button, e.g. when the runtime switches apps.
// Their later releases are ignored.
func (m *Machine) Reset() { m.b = [3]held{} }
