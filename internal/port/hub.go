package port

import (
	"context"

	"github.com/connorcarpenter/pixie/internal/core/input"
)

// Hub joins lockstep multiplayer sessions (§7.4). Interface only.
type Hub interface {
	Join(ctx context.Context, room, app string, seed uint64) (Session, error)
}

// Session is one multiplayer game.
type Session interface {
	Send(ev input.Event) error // local input
	Steps() <-chan Step
	Close() error
}

// Step is the input of tick T for every player, in stream order.
type Step struct {
	T      int
	Events []input.Event
}
