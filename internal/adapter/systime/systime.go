// Package systime is the real clock of this computer: port.Time.
package systime

import (
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

// Time is port.Time over package time.
type Time struct{}

var _ port.Time = Time{}

// Now returns the current time.
func (Time) Now() time.Time { return time.Now() }

// NewTimer starts a timer.
func (Time) NewTimer(d time.Duration) port.Timer { return timer{time.NewTimer(d)} }

type timer struct{ t *time.Timer }

func (t timer) C() <-chan time.Time { return t.t.C }

func (t timer) Stop() bool { return t.t.Stop() }

// Reset restarts the timer; since Go 1.23 no stale value is left on C.
func (t timer) Reset(d time.Duration) { t.t.Reset(d) }
