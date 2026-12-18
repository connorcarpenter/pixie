// Package clockface shows the clock's local time, and on Select the
// latest sensor reads (spec §7.5). It proves the wall-time and sensor
// paths, so it is not deterministic and is single-player only.
package clockface

import (
	"strconv"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

// ID is the app's ID.
const ID = "clock"

// Timing.
const (
	TickMs    = 250
	SensorsMs = 3000 // how long Select shows the sensors
)

var (
	timeColor = frame.RGB(255, 255, 255)
	secColor  = frame.RGB(0, 120, 255)
	tempColor = frame.RGB(255, 140, 0)
	luxColor  = frame.RGB(255, 230, 0)
)

const iconPix = `# clock: a clock face, 8x8
size 8x8
palette . #000000
palette o #2878FF
palette w #FFFFFF
frame 1000ms
..oooo..
.o....o.
o...w..o
o...w..o
o...www.
o......o
.o....o.
..oooo..
`

// Info registers the clock face.
var Info = appkit.Info{
	ID:            ID,
	Name:          "Clock",
	Icon:          appkit.MustPix(iconPix),
	Deterministic: false,
	New:           func(uint64, map[string]string) appkit.App { return &Face{} },
}

// Face is the running clock face.
type Face struct {
	now     appkit.WallTime
	hasTime bool
	sensors appkit.Sensors
	hasRead bool
	showMs  int // > 0 while the sensors are shown
}

// TickEvery implements appkit.App.
func (c *Face) TickEvery() int { return TickMs }

// Init implements appkit.App.
func (c *Face) Init() []appkit.Effect { return nil }

// Update implements appkit.App.
func (c *Face) Update(msg appkit.Msg) []appkit.Effect {
	switch m := msg.(type) {
	case appkit.WallTime:
		c.now, c.hasTime = m, true
	case appkit.Sensors:
		c.sensors, c.hasRead = m, true
	case appkit.Tick:
		c.showMs = max(0, c.showMs-TickMs)
	case appkit.Input:
		if m.Kind == input.Tap && m.Button == input.Select {
			c.showMs = SensorsMs
		}
	}
	return nil
}

// View implements appkit.App.
func (c *Face) View(f *frame.Frame) {
	if c.showMs > 0 {
		c.viewSensors(f)
		return
	}
	h, m := "--", "--"
	if c.hasTime {
		h12 := c.now.Hour % 12
		if h12 == 0 {
			h12 = 12
		}
		h = strconv.Itoa(h12)
		m = pad2(c.now.Minute)
	}
	w := font.Small.Width(h) + 1 + 1 + 1 + font.Small.Width(m)
	x := (frame.W - w) / 2
	x = f.Text(font.Small, h, x, 0, timeColor)
	f.Set(x, 1, timeColor)
	f.Set(x, 4, timeColor)
	f.Text(font.Small, m, x+2, 0, timeColor)
	if c.hasTime {
		f.Fill(0, 7, c.now.Second*frame.W/60+1, 1, secColor)
	}
}

func (c *Face) viewSensors(f *frame.Frame) {
	var s string
	color := tempColor
	switch {
	case !c.hasRead:
		s = "WAIT"
	case c.showMs > SensorsMs/2:
		s = "T" + orDash(c.sensors.TempC, c.sensors.HasTemp) + " H" + orDash(c.sensors.Humidity, c.sensors.HasHum)
	default:
		s, color = "LUX "+strconv.Itoa(c.sensors.Lux), luxColor
	}
	f.Text(font.Tiny, s, (frame.W-font.Tiny.Width(s))/2, 1, color)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func orDash(v int, ok bool) string {
	if !ok {
		return "--"
	}
	return strconv.Itoa(v)
}
