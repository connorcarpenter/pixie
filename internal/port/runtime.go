package port

import (
	"time"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

// FrameStatus reports frame delivery to the loop (§6.3): Waiting when a
// frame enters the empty mailbox; otherwise the last enqueued frame was
// delivered, or failed with Err.
type FrameStatus struct {
	Waiting bool
	Err     error
}

// Display shows frames. Frame never blocks: a newer frame replaces one
// not yet sent.
type Display interface {
	Frame(f frame.Frame)
	Status() <-chan FrameStatus
	// Stop stops sending, cancelling any request in flight.
	Stop()
}

// Input delivers raw button edges. Resets fires when edges were lost, so
// the gesture state must be reset (all buttons released).
type Input interface {
	Raw() <-chan input.Edge
	Resets() <-chan struct{}
}

// Sound plays RTTTL melodies. A newer melody replaces one not yet played.
type Sound interface {
	Play(rtttl string)
}

// Reading is one sensor read.
type Reading struct {
	Lux      int
	TempC    int
	Humidity int
	HasTemp  bool
	HasHum   bool
}

// Sensors delivers sensor reads.
type Sensors interface {
	Readings() <-chan Reading
}

// Time is the clock of the host, faked in tests.
type Time interface {
	Now() time.Time
	NewTimer(d time.Duration) Timer
}

// Timer fires once on C after its duration.
type Timer interface {
	C() <-chan time.Time
	// Stop prevents the timer from firing; it reports whether it was
	// still pending.
	Stop() bool
	// Reset makes a stopped or fired timer fire after d.
	Reset(d time.Duration)
}

// Sleep waits for d on t, or until done is closed. It reports whether d
// passed.
func Sleep(t Time, d time.Duration, done <-chan struct{}) bool {
	tm := t.NewTimer(d)
	defer tm.Stop()
	select {
	case <-tm.C():
		return true
	case <-done:
		return false
	}
}
