// Package runguard keeps one-shot commands away from a clock that a pixie
// run is using (spec §6.6).
package runguard

import (
	"context"
	"fmt"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

// ResetHint is the line printed for a leftover run file.
const ResetHint = "A crashed pixie run left the buttons blocked; run: pixie run --reset"

// RetryAfter is the wait before the one retry of a failed liveness check.
const RetryAfter = 2 * time.Second

// LiveError means a live run owns the clock.
type LiveError struct{ Owner string }

func (e *LiveError) Error() string {
	return fmt.Sprintf("pixie run on %s is using this clock; stop it first (Ctrl+C there, or Quit on the Desktop)", e.Owner)
}

// Guard checks the run file before a command changes the clock.
type Guard struct {
	Live port.LiveCheck
	Time port.Time
	Log  port.Log
}

// IsLive asks the run's listener whether it is alive, once more after
// RetryAfter if the first ask fails.
func (g Guard) IsLive(ctx context.Context, s port.RunState) bool {
	if s.Alive == "" {
		return false
	}
	if g.Live.Alive(ctx, s.Alive) {
		return true
	}
	if !port.Sleep(g.Time, RetryAfter, ctx.Done()) {
		return false
	}
	return g.Live.Alive(ctx, s.Alive)
}

// Check returns a *LiveError if a live run owns the clock, and logs the
// reset hint for a leftover run file. Clocks without run files pass.
func (g Guard) Check(ctx context.Context, c port.Clock) error {
	h, ok := c.(port.RunHost)
	if !ok {
		return nil
	}
	s, found, err := h.ReadRunFile(ctx)
	if err != nil {
		return fmt.Errorf("read the run file: %w", err)
	}
	if !found {
		return nil
	}
	if g.IsLive(ctx, s) {
		return &LiveError{Owner: s.Owner}
	}
	if g.Log != nil {
		g.Log.Logf(port.Warn, "%s", ResetHint)
	}
	return nil
}
