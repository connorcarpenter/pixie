// Package desktop is the app picker (spec §7.2): one app at a time, its
// icon on the left and its name on the right. Left and Right choose,
// Select starts it; the last entry, Quit, ends the run.
package desktop

import (
	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

// ID is the Desktop's app ID.
const ID = "desktop"

// Layout and timing.
const (
	TickMs  = appkit.MinTickMs
	labelX  = 9
	labelY  = 2
	labelW  = frame.W - labelX
	pauseMs = 1000 // before and after scrolling a long name
)

var nameColor = frame.RGB(255, 255, 255)

// DoorPix is the Quit icon; assets/icons/door.pix is the same file.
const DoorPix = `# door: an open door, for Quit, 8x8
size 8x8
palette . #000000
palette f #8A8A8A
palette d #A0522D
palette k #FFD700
palette l #FFF3B0
frame 1000ms
.ffffff.
.fdddlf.
.fdddlf.
.fddklf.
.fdddlf.
.fdddlf.
.fdddlf.
.ffffff.
`

const iconPix = `# desktop: four app tiles, 8x8
size 8x8
palette . #000000
palette r #FF2828
palette g #00C83C
palette b #2878FF
palette y #FFC800
frame 1000ms
........
.rr..gg.
.rr..gg.
........
........
.bb..yy.
.bb..yy.
........
`

var door = appkit.MustPix(DoorPix)

// Info returns the Desktop over apps (the Desktop itself is skipped).
func Info(apps []appkit.Info) appkit.Info {
	var entries []entry
	for _, a := range apps {
		if a.ID != ID {
			entries = append(entries, entry{id: a.ID, name: a.Name, icon: a.Icon})
		}
	}
	entries = append(entries, entry{name: "Quit", icon: door})
	return appkit.Info{
		ID:            ID,
		Name:          "Desktop",
		Icon:          appkit.MustPix(iconPix),
		Deterministic: true,
		New: func(uint64, map[string]string) appkit.App {
			return &Desktop{entries: entries}
		},
	}
}

type entry struct {
	id   string // "" for Quit
	name string
	icon sprite.Sprite
}

// Desktop is the running Desktop.
type Desktop struct {
	entries []entry
	sel     int
	ms      int // since the selection changed, for animation and scrolling
}

// TickEvery implements appkit.App.
func (d *Desktop) TickEvery() int { return TickMs }

// Init implements appkit.App.
func (d *Desktop) Init() []appkit.Effect { return nil }

// Update implements appkit.App.
func (d *Desktop) Update(msg appkit.Msg) []appkit.Effect {
	switch m := msg.(type) {
	case appkit.Tick:
		d.ms += TickMs
	case appkit.Resumed:
		d.ms = 0
	case appkit.Input:
		return d.input(m.Event)
	}
	return nil
}

func (d *Desktop) input(ev input.Event) []appkit.Effect {
	n := len(d.entries)
	switch {
	case ev.Kind == input.Tap && ev.Button == input.Select:
		if e := d.entries[d.sel]; e.id != "" {
			return []appkit.Effect{appkit.Launch{ID: e.id}}
		}
		return []appkit.Effect{appkit.Exit{}}
	case ev.Kind == input.Press || ev.Kind == input.Repeat:
		switch ev.Button {
		case input.Left:
			d.sel = (d.sel - 1 + n) % n
			d.ms = 0
		case input.Right:
			d.sel = (d.sel + 1) % n
			d.ms = 0
		}
	}
	return nil
}

// Selected returns the name of the selected entry.
func (d *Desktop) Selected() string { return d.entries[d.sel].name }

// View implements appkit.App.
func (d *Desktop) View(f *frame.Frame) {
	e := d.entries[d.sel]
	f.Text(font.Tiny, e.name, labelX-scroll(font.Tiny.Width(e.name), d.ms), labelY, nameColor)
	f.Fill(0, 0, labelX, frame.H, frame.Black)
	f.Blit(appkit.FrameAt(e.icon, d.ms), 0, 0)
}

// scroll returns how far a name w pixels wide is scrolled ms after it was
// selected: still for pauseMs, one pixel per tick to its end, still for
// pauseMs, then again from the start.
func scroll(w, ms int) int {
	over := w - labelW
	if over <= 0 {
		return 0
	}
	period := 2*pauseMs + over*TickMs
	ms %= period
	return min(over, max(0, ms-pauseMs)/TickMs)
}
