// Package buttons receives the clock's button callbacks (spec §6.4) and
// answers liveness checks of pixie runs (§6.6).
package buttons

import (
	"context"
	"net/http"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

// AliveTimeout is how long a run has to answer a liveness check.
const AliveTimeout = time.Second

// LiveCheck asks a run's listener whether it is alive.
type LiveCheck struct{ HTTP *http.Client }

var _ port.LiveCheck = LiveCheck{}

// NewLiveCheck returns the LiveCheck with a 1 s timeout.
func NewLiveCheck() LiveCheck { return LiveCheck{HTTP: &http.Client{Timeout: AliveTimeout}} }

// Alive reports whether GET url answers 200.
func (l LiveCheck) Alive(ctx context.Context, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
