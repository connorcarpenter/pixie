// Package porttest holds in-memory fakes of the ports, for tests.
package porttest

import (
	"sort"
	"sync"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

// Time is a fake port.Time. Time stands still until Advance.
type Time struct {
	mu     sync.Mutex
	now    time.Time
	seq    int
	timers []*timer
}

var _ port.Time = (*Time)(nil)

// NewTime returns a fake clock at start.
func NewTime(start time.Time) *Time { return &Time{now: start} }

// Now returns the fake time.
func (t *Time) Now() time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.now
}

// NewTimer returns a timer that fires when Advance passes its deadline.
func (t *Time) NewTimer(d time.Duration) port.Timer {
	tm := &timer{t: t, c: make(chan time.Time, 1)}
	tm.Reset(d)
	return tm
}

// Pending returns the number of timers not yet fired or stopped.
func (t *Time) Pending() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.timers)
}

// Advance moves time forward by d, firing due timers in deadline order
// (creation order on ties), with Now at each timer's deadline as it fires.
func (t *Time) Advance(d time.Duration) {
	t.mu.Lock()
	end := t.now.Add(d)
	for {
		sort.SliceStable(t.timers, func(i, j int) bool {
			a, b := t.timers[i], t.timers[j]
			if !a.at.Equal(b.at) {
				return a.at.Before(b.at)
			}
			return a.seq < b.seq
		})
		if len(t.timers) == 0 || t.timers[0].at.After(end) {
			break
		}
		tm := t.timers[0]
		t.timers = t.timers[1:]
		tm.pending = false
		t.now = tm.at
		select {
		case tm.c <- tm.at:
		default:
		}
	}
	t.now = end
	t.mu.Unlock()
}

type timer struct {
	t       *Time
	c       chan time.Time
	at      time.Time
	seq     int
	pending bool
}

func (tm *timer) C() <-chan time.Time { return tm.c }

func (tm *timer) Stop() bool {
	tm.t.mu.Lock()
	defer tm.t.mu.Unlock()
	return tm.remove()
}

func (tm *timer) remove() bool {
	if !tm.pending {
		return false
	}
	for i, o := range tm.t.timers {
		if o == tm {
			tm.t.timers = append(tm.t.timers[:i], tm.t.timers[i+1:]...)
			break
		}
	}
	tm.pending = false
	return true
}

func (tm *timer) Reset(d time.Duration) {
	tm.t.mu.Lock()
	defer tm.t.mu.Unlock()
	tm.remove()
	select { // drop a stale fire, as time.Timer does since Go 1.23
	case <-tm.c:
	default:
	}
	tm.t.seq++
	tm.at, tm.seq, tm.pending = tm.t.now.Add(d), tm.t.seq, true
	tm.t.timers = append(tm.t.timers, tm)
}
