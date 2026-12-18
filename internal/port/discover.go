package port

import "context"

// Discoverer finds candidate clock addresses. It does not identify them;
// the clocks use case probes each with a ClockOpener.
type Discoverer interface {
	// Broadcast sends FIND_AWTRIX and returns the addresses that answered.
	Broadcast(ctx context.Context) ([]string, error)
	// Scan probes the /24 networks of this computer and returns the
	// addresses that answered HTTP.
	Scan(ctx context.Context) ([]string, error)
}
