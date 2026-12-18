package snake

import (
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/core/rtttl"
)

func newGame(t *testing.T, saved map[string]string) *Game {
	t.Helper()
	g := New(1, saved).(*Game)
	g.Init()
	g.food = point{31, 0} // out of the way unless a test moves it
	return g
}

func press(b input.Button) appkit.Msg {
	return appkit.Input{Event: input.Event{Kind: input.Press, Button: b}}
}

var tap = appkit.Input{Event: input.Event{Kind: input.Tap, Button: input.Select}}

func tick(g *Game, n int) []appkit.Effect {
	var out []appkit.Effect
	for i := 0; i < n; i++ {
		out = append(out, g.Update(appkit.Tick{N: i})...)
	}
	return out
}

func head(g *Game) point { return g.body[0] }

func TestStartsHeadingRightOnRow3(t *testing.T) {
	g := newGame(t, nil)
	if head(g) != (point{2, 3}) || len(g.body) != 3 || g.TickEvery() != StartMs {
		t.Fatalf("body %v, tick %d", g.body, g.TickEvery())
	}
	tick(g, 1)
	if head(g) != (point{3, 3}) || g.body[2] != (point{1, 3}) {
		t.Errorf("after a tick: %v", g.body)
	}
}

func TestWrapsAtEdges(t *testing.T) {
	g := newGame(t, nil)
	tick(g, 30)
	if head(g) != (point{0, 3}) {
		t.Errorf("head %v", head(g))
	}
	g.Update(press(input.Left)) // up
	tick(g, 4)
	if head(g) != (point{0, 7}) {
		t.Errorf("head %v", head(g))
	}
}

func TestRelativeSteering(t *testing.T) {
	g := newGame(t, nil)
	g.Update(press(input.Right)) // right → down
	tick(g, 1)
	if head(g) != (point{2, 4}) {
		t.Fatalf("head %v", head(g))
	}
	g.Update(press(input.Right)) // down → left
	tick(g, 1)
	if head(g) != (point{1, 4}) {
		t.Fatalf("head %v", head(g))
	}
	g.Update(press(input.Left)) // left → down
	tick(g, 1)
	if head(g) != (point{1, 5}) {
		t.Errorf("head %v", head(g))
	}
}

func TestOneTurnPerTickSecondQueuedThirdDropped(t *testing.T) {
	g := newGame(t, nil)
	g.Update(press(input.Left))  // up
	g.Update(press(input.Left))  // then left
	g.Update(press(input.Right)) // dropped
	tick(g, 1)
	if head(g) != (point{2, 2}) {
		t.Fatalf("first tick: head %v", head(g))
	}
	tick(g, 1)
	if head(g) != (point{1, 2}) {
		t.Fatalf("second tick: head %v", head(g))
	}
	tick(g, 1)
	if head(g) != (point{0, 2}) {
		t.Errorf("third tick (no turn left): head %v", head(g))
	}
}

func TestEatGrowsSpeedsUpAndPlaysSound(t *testing.T) {
	g := newGame(t, nil)
	g.food = point{3, 3}
	fx := tick(g, 1)
	if len(g.body) != 4 || g.eaten != 1 || g.TickEvery() != StartMs-StepMs {
		t.Errorf("len %d eaten %d tick %d", len(g.body), g.eaten, g.TickEvery())
	}
	if len(fx) != 1 || fx[0] != (appkit.PlaySound{RTTTL: EatSound}) {
		t.Errorf("effects %v", fx)
	}
	if g.onBody(g.food, len(g.body)) {
		t.Error("new food on the snake")
	}
}

func TestSpeedCurve(t *testing.T) {
	g := newGame(t, nil)
	for eaten, want := range map[int]int{0: 300, 1: 290, 12: 180, 13: 170, 14: 170, 100: 170} {
		g.eaten = eaten
		if got := g.TickEvery(); got != want {
			t.Errorf("eaten %d: %d ms, want %d", eaten, got, want)
		}
	}
}

func TestSelfCollisionDiesThenShowsScoreAndRestarts(t *testing.T) {
	g := newGame(t, map[string]string{BestKey: "1"})
	// A long snake curled so that turning into itself kills it.
	g.body = []point{{5, 3}, {4, 3}, {3, 3}, {3, 4}, {4, 4}, {5, 4}, {6, 4}}
	g.Update(press(input.Right)) // down into (5,4)
	fx := tick(g, 1)
	if g.phase != dying || len(fx) != 1 || fx[0] != (appkit.PlaySound{RTTTL: DeathSound}) {
		t.Fatalf("phase %v effects %v", g.phase, fx)
	}
	if g.TickEvery() != blinkMs {
		t.Errorf("dying tick %d", g.TickEvery())
	}
	fx = tick(g, dyingMs/blinkMs)
	if g.phase != over {
		t.Fatalf("phase %v after 1 s", g.phase)
	}
	if len(fx) != 1 || fx[0] != (appkit.Store{Key: BestKey, Value: "4"}) {
		t.Errorf("effects %v", fx)
	}
	var f frame.Frame
	g.View(&f)
	if f.Equal(&frame.Frame{}) {
		t.Error("score screen is blank")
	}
	g.Update(press(input.Left)) // ignored
	g.Update(tap)
	if g.phase != playing || len(g.body) != 3 || g.best != 4 {
		t.Errorf("after restart: phase %v body %v best %d", g.phase, g.body, g.best)
	}
}

func TestMovingIntoTheTailIsSafe(t *testing.T) {
	g := newGame(t, nil)
	// A 2x2 loop: the head moves to where the tail just left.
	g.body = []point{{3, 3}, {3, 4}, {2, 4}, {2, 3}}
	g.dir = up
	g.Update(press(input.Left)) // up → left, into (2,3), the tail
	tick(g, 1)
	if g.phase != playing {
		t.Errorf("died moving into the tail")
	}
}

func TestWinOnTinyBoard(t *testing.T) {
	g := New(7, nil).(*Game)
	g.w, g.h = 4, 1
	g.Init()
	if g.body[0] != (point{2, 0}) || g.food != (point{3, 0}) {
		t.Fatalf("body %v food %v", g.body, g.food)
	}
	fx := tick(g, 1)
	if g.phase != won {
		t.Fatalf("phase %v", g.phase)
	}
	if len(fx) != 2 || fx[1] != (appkit.Store{Key: BestKey, Value: "1"}) {
		t.Errorf("effects %v", fx)
	}
	g.Update(tap)
	if g.phase != playing {
		t.Error("tap did not restart")
	}
}

func TestPause(t *testing.T) {
	g := newGame(t, nil)
	g.Update(tap)
	g.Update(press(input.Right)) // ignored while paused
	tick(g, 3)
	if head(g) != (point{2, 3}) {
		t.Errorf("moved while paused: %v", head(g))
	}
	var f frame.Frame
	g.View(&f)
	if f.At(13, 2) != pauseColor || f.At(18, 5) != pauseColor {
		t.Error("no pause sign")
	}
	g.Update(tap)
	tick(g, 1)
	if head(g) != (point{3, 3}) {
		t.Errorf("did not resume straight: %v", head(g))
	}
}

func TestBadSavedBestIsZero(t *testing.T) {
	for _, v := range []string{"", "x", "-3"} {
		if g := New(1, map[string]string{BestKey: v}).(*Game); g.best != 0 {
			t.Errorf("%q: best %d", v, g.best)
		}
	}
}

func TestSoundsParse(t *testing.T) {
	for _, s := range []string{EatSound, DeathSound} {
		if _, err := rtttl.Parse(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// script plays a fixed input script and returns every frame.
func script(seed uint64) []string {
	g := Info.New(seed, nil)
	g.Init()
	var frames []string
	moves := "..R....R..L...L.R.....L..R..."
	for i := 0; i < 400; i++ {
		switch moves[i%len(moves)] {
		case 'L':
			g.Update(press(input.Left))
		case 'R':
			g.Update(press(input.Right))
		}
		if i%97 == 96 {
			g.Update(tap)
		}
		g.Update(appkit.Tick{N: i})
		var f frame.Frame
		g.View(&f)
		frames = append(frames, f.Art(nil))
	}
	return frames
}

func TestDeterminism(t *testing.T) {
	a, b, c := script(42), script(42), script(43)
	if strings.Join(a, "") != strings.Join(b, "") {
		t.Error("same seed and script gave different frames")
	}
	if strings.Join(a, "") == strings.Join(c, "") {
		t.Error("the seed does not matter")
	}
}

func TestIcon(t *testing.T) {
	if Info.Icon.W != 8 || Info.Icon.H != 8 || !Info.Deterministic {
		t.Errorf("info %+v", Info)
	}
}
