// Package setup waits for a clock that has just joined Wi-Fi and sets its
// time zone and display format.
package setup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
)

// Waiter searches until the clock answers.
type Waiter struct {
	Clocks  clocks.Resolver
	Time    port.Time
	Timeout time.Duration // give up after; 0: 5 minutes
	Poll    time.Duration // between searches; 0: 2 s
}

// Wait searches until a clock matching req answers, the timeout passes,
// or the search fails in a way a retry cannot fix.
func (w Waiter) Wait(ctx context.Context, req clocks.Request) (clocks.Found, error) {
	timeout, poll := w.Timeout, w.Poll
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	if poll == 0 {
		poll = 2 * time.Second
	}
	deadline := w.Time.Now().Add(timeout)
	var lastErr error
	for {
		f, err := w.Clocks.Resolve(ctx, req)
		if err == nil {
			return f, nil
		}
		if errors.Is(err, clocks.ErrNoChoice) || ctx.Err() != nil {
			return clocks.Found{}, err
		}
		lastErr = err
		if !w.Time.Now().Add(poll).Before(deadline) || !port.Sleep(w.Time, poll, ctx.Done()) {
			return clocks.Found{}, fmt.Errorf("clock not found: %w", lastErr)
		}
	}
}

// Configure sets the time zone and the US display format.
func Configure(ctx context.Context, c port.Clock, z tz.Zone) error {
	if err := c.SetZone(ctx, z); err != nil {
		return err
	}
	return c.SetFormat(ctx, port.USFormat)
}
