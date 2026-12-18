// Package lockstep runs an app from a multiplayer Step stream (spec §7.4):
// for each tick T, every event stamped T in stream order, then Tick{T}.
// Every peer that applies the same stream to the same app and seed draws
// the same frames. Networking (port.Hub) is not implemented yet.
package lockstep

import (
	"fmt"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Peer is one participant's copy of the app.
type Peer struct {
	app  appkit.App
	next int
}

// NewPeer starts app (already built with the session's seed).
func NewPeer(app appkit.App) (*Peer, []appkit.Effect) {
	return &Peer{app: app}, app.Init()
}

// Apply applies step s, which must be the next tick.
func (p *Peer) Apply(s port.Step) ([]appkit.Effect, error) {
	if s.T != p.next {
		return nil, fmt.Errorf("lockstep: got tick %d, want %d", s.T, p.next)
	}
	p.next++
	var out []appkit.Effect
	for _, ev := range s.Events {
		if ev.Kind == input.LongPress || (ev.Button == input.Select && ev.Kind == input.Press) {
			continue // runtime-only; never part of the game (§7.4)
		}
		ev.T = s.T
		out = append(out, p.app.Update(appkit.Input{Event: ev})...)
	}
	out = append(out, p.app.Update(appkit.Tick{N: s.T})...)
	return out, nil
}

// View draws the app.
func (p *Peer) View() frame.Frame {
	var f frame.Frame
	p.app.View(&f)
	return f
}
