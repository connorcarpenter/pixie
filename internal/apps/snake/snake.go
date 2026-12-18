// Package snake is Snake on the 32×8 screen (spec §7.3): relative
// steering, wrapping edges, speeding up as it eats.
package snake

import (
	"strconv"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/core/prng"
)

// ID is the app's ID; BestKey is the saved best score.
const (
	ID      = "snake"
	BestKey = ID + ".best"
)

// Speed: the tick period starts at StartMs and drops by StepMs per food,
// down to MinMs.
const (
	StartMs = 300
	StepMs  = 10
	MinMs   = 170
	dyingMs = 1000
	blinkMs = appkit.MinTickMs
	idleMs  = 250
)

// Sounds.
const (
	EatSound   = "eat:d=32,o=6,b=180:c,g"
	DeathSound = "die:d=8,o=5,b=140:g,e,4c"
)

var (
	headColor  = frame.RGB(120, 255, 60)
	bodyColor  = frame.RGB(0, 170, 40)
	foodColor  = frame.RGB(255, 40, 40)
	deadColor  = frame.RGB(255, 255, 255)
	pauseColor = frame.RGB(255, 255, 255)
	scoreColor = frame.RGB(255, 255, 255)
	bestColor  = frame.RGB(255, 200, 0)
)

const iconPix = `# snake, 8x8
size 8x8
palette . #000000
palette h #78FF3C
palette b #00AA28
palette f #FF2828
frame 1000ms
........
.....f..
........
.bbbh...
.b......
.bbbbb..
.....b..
........
`

// Info registers Snake.
var Info = appkit.Info{
	ID:            ID,
	Name:          "Snake",
	Icon:          appkit.MustPix(iconPix),
	Deterministic: true,
	New:           New,
}

type point struct{ x, y int }

// Directions, clockwise.
const (
	right = iota
	down
	left
	up
)

var steps = [4]point{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}

type phase int

const (
	playing phase = iota
	dying
	over
	won
)

// Game is one Snake app.
type Game struct {
	w, h   int
	rng    *prng.PCG
	body   []point // head first
	dir    int
	turns  []int // +1 clockwise, -1 counter-clockwise; at most 2
	food   point
	eaten  int
	phase  phase
	paused bool
	dyingT int // ms since death
	blink  bool
	best   int
}

// New makes a game. Only the best score is read from saved.
func New(seed uint64, saved map[string]string) appkit.App {
	best, err := strconv.Atoi(saved[BestKey])
	if err != nil || best < 0 {
		best = 0
	}
	return &Game{w: frame.W, h: frame.H, rng: prng.New(seed), best: best}
}

func (g *Game) reset() []appkit.Effect {
	y := min(3, g.h-1)
	g.body = []point{{2, y}, {1, y}, {0, y}}
	g.dir = right
	g.turns = nil
	g.eaten = 0
	g.phase = playing
	g.paused = false
	return g.placeFood()
}

// placeFood puts food on a random free cell, or wins if there is none.
func (g *Game) placeFood() []appkit.Effect {
	free := g.w*g.h - len(g.body)
	if free <= 0 {
		g.phase = won
		return g.score()
	}
	n := g.rng.IntN(free)
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			if g.onBody(point{x, y}, len(g.body)) {
				continue
			}
			if n == 0 {
				g.food = point{x, y}
				return nil
			}
			n--
		}
	}
	return nil
}

// onBody reports whether p is one of the first n body cells.
func (g *Game) onBody(p point, n int) bool {
	for _, b := range g.body[:n] {
		if b == p {
			return true
		}
	}
	return false
}

// Score is the length gained.
func (g *Game) Score() int { return len(g.body) - 3 }

// score records a finished game's best score.
func (g *Game) score() []appkit.Effect {
	if s := g.Score(); s > g.best {
		g.best = s
		return []appkit.Effect{appkit.Store{Key: BestKey, Value: strconv.Itoa(s)}}
	}
	return nil
}

// TickEvery implements appkit.App.
func (g *Game) TickEvery() int {
	switch g.phase {
	case playing:
		return max(MinMs, StartMs-StepMs*g.eaten)
	case dying:
		return blinkMs
	}
	return idleMs
}

// Init implements appkit.App.
func (g *Game) Init() []appkit.Effect { return g.reset() }

// Update implements appkit.App.
func (g *Game) Update(msg appkit.Msg) []appkit.Effect {
	switch m := msg.(type) {
	case appkit.Input:
		return g.input(m.Event)
	case appkit.Tick:
		return g.tick()
	}
	return nil
}

func (g *Game) input(ev input.Event) []appkit.Effect {
	switch {
	case ev.Kind == input.Tap && ev.Button == input.Select:
		switch g.phase {
		case playing:
			g.paused = !g.paused
			g.turns = nil
		case over, won:
			return g.reset()
		}
	case ev.Kind == input.Press && g.phase == playing && !g.paused && len(g.turns) < 2:
		switch ev.Button {
		case input.Left:
			g.turns = append(g.turns, -1)
		case input.Right:
			g.turns = append(g.turns, +1)
		}
	}
	return nil
}

func (g *Game) tick() []appkit.Effect {
	switch g.phase {
	case playing:
		if !g.paused {
			return g.move()
		}
	case dying:
		g.dyingT += blinkMs
		g.blink = !g.blink
		if g.dyingT >= dyingMs {
			g.phase = over
			return g.score()
		}
	}
	return nil
}

func (g *Game) move() []appkit.Effect {
	if len(g.turns) > 0 {
		g.dir = (g.dir + g.turns[0] + 4) % 4
		g.turns = g.turns[1:]
	}
	s, head := steps[g.dir], g.body[0]
	next := point{(head.x + s.x + g.w) % g.w, (head.y + s.y + g.h) % g.h}
	grow := next == g.food
	// The tail moves out of the way unless the snake grows.
	n := len(g.body)
	if !grow {
		n--
	}
	if g.onBody(next, n) {
		g.phase, g.dyingT, g.blink = dying, 0, false
		return []appkit.Effect{appkit.PlaySound{RTTTL: DeathSound}}
	}
	if grow {
		g.body = append([]point{next}, g.body...)
		g.eaten++
		return append([]appkit.Effect{appkit.PlaySound{RTTTL: EatSound}}, g.placeFood()...)
	}
	copy(g.body[1:], g.body[:len(g.body)-1])
	g.body[0] = next
	return nil
}

// View implements appkit.App.
func (g *Game) View(f *frame.Frame) {
	switch g.phase {
	case playing, dying:
		if g.phase == playing {
			f.Set(g.food.x, g.food.y, foodColor)
		}
		if g.phase == dying && g.blink {
			return
		}
		for i := len(g.body) - 1; i >= 0; i-- {
			c := bodyColor
			switch {
			case g.phase == dying:
				c = deadColor
			case i == 0:
				c = headColor
			}
			f.Set(g.body[i].x, g.body[i].y, c)
		}
		if g.paused {
			f.Fill(13, 2, 2, 4, pauseColor)
			f.Fill(17, 2, 2, 4, pauseColor)
		}
	case over:
		f.Text(font.Small, strconv.Itoa(g.Score()), 0, 1, scoreColor)
		best := "B" + strconv.Itoa(g.best)
		f.Text(font.Small, best, frame.W-font.Small.Width(best), 1, bestColor)
	case won:
		f.Text(font.Small, "WIN", 0, 1, headColor)
		s := strconv.Itoa(g.Score())
		f.Text(font.Small, s, frame.W-font.Small.Width(s), 1, scoreColor)
	}
}
