package lockstep

import (
	"context"
	"sync"
	"testing"

	"github.com/connorcarpenter/pixie/internal/apps/snake"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/port"
)

// fakeHub is an in-memory port.Hub: sessions in one room share one
// stream; Tick closes tick T and sends its Step to everyone.
type fakeHub struct {
	mu       sync.Mutex
	sessions []*fakeSession
	pending  []input.Event
	t        int
}

var _ port.Hub = (*fakeHub)(nil)

func (h *fakeHub) Join(_ context.Context, room, app string, seed uint64) (port.Session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := &fakeSession{hub: h, player: len(h.sessions), steps: make(chan port.Step, 1024)}
	h.sessions = append(h.sessions, s)
	return s, nil
}

func (h *fakeHub) Tick() {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := port.Step{T: h.t, Events: h.pending}
	h.pending, h.t = nil, h.t+1
	for _, s := range h.sessions {
		s.steps <- st
	}
}

type fakeSession struct {
	hub    *fakeHub
	player int
	steps  chan port.Step
}

func (s *fakeSession) Send(ev input.Event) error {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	ev.Player = s.player
	s.hub.pending = append(s.hub.pending, ev)
	return nil
}
func (s *fakeSession) Steps() <-chan port.Step { return s.steps }
func (s *fakeSession) Close() error            { return nil }

// play runs two peers through the hub for n ticks, each sending its own
// scripted turns, and returns both frame histories.
func play(t *testing.T, seedA, seedB uint64, n int) ([]frame.Frame, []frame.Frame) {
	t.Helper()
	hub := &fakeHub{}
	var peers [2]*Peer
	var sess [2]port.Session
	for i, seed := range []uint64{seedA, seedB} {
		s, err := hub.Join(context.Background(), "room", snake.ID, seed)
		if err != nil {
			t.Fatal(err)
		}
		sess[i] = s
		peers[i], _ = NewPeer(snake.New(seed, nil))
	}
	var hist [2][]frame.Frame
	for tick := range n {
		// Player 0 turns every 7 ticks, player 1 every 11; a Select Press
		// and a LongPress must be ignored.
		if tick%7 == 3 {
			sess[0].Send(input.Event{Kind: input.Press, Button: input.Left})
		}
		if tick%11 == 5 {
			sess[1].Send(input.Event{Kind: input.Press, Button: input.Right})
		}
		if tick == 100 {
			sess[1].Send(input.Event{Kind: input.LongPress, Button: input.Select})
		}
		hub.Tick()
		for i := range peers {
			st := <-sess[i].Steps()
			if _, err := peers[i].Apply(st); err != nil {
				t.Fatal(err)
			}
			hist[i] = append(hist[i], peers[i].View())
		}
	}
	return hist[0], hist[1]
}

func TestTwoSnakesStayInLockstepFor500Ticks(t *testing.T) {
	a, b := play(t, 42, 42, 500)
	changes := 0
	for i := range a {
		if !a[i].Equal(&b[i]) {
			t.Fatalf("tick %d: peers differ", i)
		}
		if i > 0 && !a[i].Equal(&a[i-1]) {
			changes++
		}
	}
	if changes < 50 {
		t.Errorf("only %d frame changes; the game did not run", changes)
	}
}

func TestDifferentSeedsDiverge(t *testing.T) {
	a, b := play(t, 1, 2, 200)
	for i := range a {
		if !a[i].Equal(&b[i]) {
			return
		}
	}
	t.Error("seeds 1 and 2 drew the same 200 frames")
}

func TestApplyRejectsOutOfOrderTicks(t *testing.T) {
	p, _ := NewPeer(snake.New(1, nil))
	if _, err := p.Apply(port.Step{T: 1}); err == nil {
		t.Error("skipped tick accepted")
	}
}
