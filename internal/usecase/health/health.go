// Package health reads the clock's status and rates it with core/health.
package health

import (
	"context"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Check reads the clock and rates it against the zone at now. The stock
// firmware's time service is asked only for stock clocks.
func Check(ctx context.Context, c port.Clock, zone tz.Zone, now time.Time, api port.TimeAPI) ([]health.Result, error) {
	st, err := c.Status(ctx)
	if err != nil {
		return nil, err
	}
	env := health.Env{Zone: zone, Now: now}
	if st.Kind == health.KindStock {
		env.TimeAPIErr = api.Check(ctx)
	}
	return health.Check(st, env), nil
}
