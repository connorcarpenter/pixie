// Package appkit is the contract between pixie's apps and the runtime
// (spec §7.1). Apps are pure: they receive messages, return effects and
// draw frames. They see no wall time, sensors or floats unless they are
// marked non-deterministic, so lockstep peers stay in step (§7.4).
package appkit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

// MinTickMs is the shortest tick period the runtime allows (F14).
const MinTickMs = 125

// App is a running app.
type App interface {
	// TickEvery returns the milliseconds between Ticks. The runtime
	// re-reads it after every Update and clamps it to MinTickMs.
	TickEvery() int
	Init() []Effect
	Update(msg Msg) []Effect
	// View draws the app into f, which the runtime has cleared. It must
	// be pure and cheap.
	View(f *frame.Frame)
}

// Msg is a message to an app.
type Msg interface{ isMsg() }

// Tick is the app's N-th tick since it was launched or resumed.
type Tick struct{ N int }

// Input is a button event. Apps never see Select Press or LongPress.
type Input struct{ input.Event }

// Resumed tells an app that the app it launched has exited.
type Resumed struct{}

// Sensors is the latest sensor read; only non-deterministic apps get it.
type Sensors struct {
	Lux, TempC, Humidity int
	HasTemp, HasHum      bool
}

// WallTime is the clock's local time; only non-deterministic apps get it,
// once when they start and then every second.
type WallTime struct{ Hour, Minute, Second int }

func (Tick) isMsg()     {}
func (Input) isMsg()    {}
func (Resumed) isMsg()  {}
func (Sensors) isMsg()  {}
func (WallTime) isMsg() {}

// Effect is something an app asks the runtime to do.
type Effect interface{ isEffect() }

// PlaySound plays an RTTTL melody.
type PlaySound struct{ RTTTL string }

// Launch starts the app with ID on top of this one.
type Launch struct{ ID string }

// Exit returns to the app below (from the Desktop: ends the run).
type Exit struct{}

// Store saves Key (which must start with the app's ID and a dot) as
// Value in the config's data. Saved data may only change what is shown,
// never game state (§7.1).
type Store struct{ Key, Value string }

// Log writes a line to the run's log.
type Log struct{ Text string }

func (PlaySound) isEffect() {}
func (Launch) isEffect()    {}
func (Exit) isEffect()      {}
func (Store) isEffect()     {}
func (Log) isEffect()       {}

// Info describes an app.
type Info struct {
	ID, Name string
	Icon     sprite.Sprite
	// Deterministic is false if the app uses WallTime or Sensors; such
	// apps are single-player only.
	Deterministic bool
	// New makes an app. saved holds the config data whose keys start
	// with ID and a dot. It is called once per launch, before Init.
	New func(seed uint64, saved map[string]string) App
}

// SavedPrefix returns the prefix of the app's keys in the config's data.
func (i Info) SavedPrefix() string { return i.ID + "." }

// Registry holds apps in a fixed order.
type Registry struct {
	infos []Info
}

// NewRegistry checks the apps and returns a registry of them, in order.
func NewRegistry(infos ...Info) (*Registry, error) {
	seen := map[string]bool{}
	for _, in := range infos {
		switch {
		case in.ID == "" || strings.ContainsAny(in.ID, ". "):
			return nil, fmt.Errorf("app id %q: must be non-empty, without dots or spaces", in.ID)
		case seen[in.ID]:
			return nil, fmt.Errorf("app id %q: registered twice", in.ID)
		case in.Name == "":
			return nil, fmt.Errorf("app %s: no name", in.ID)
		case in.New == nil:
			return nil, fmt.Errorf("app %s: no New", in.ID)
		}
		seen[in.ID] = true
	}
	if len(infos) == 0 {
		return nil, errors.New("no apps")
	}
	return &Registry{infos: infos}, nil
}

// All returns the apps in order.
func (r *Registry) All() []Info { return append([]Info(nil), r.infos...) }

// Get returns the app with id.
func (r *Registry) Get(id string) (Info, bool) {
	for _, in := range r.infos {
		if in.ID == id {
			return in, true
		}
	}
	return Info{}, false
}

// MustPix parses a built-in .pix sprite and panics if it is broken. Only
// for sprites compiled into an app, which its tests load.
func MustPix(src string) sprite.Sprite {
	s, err := sprite.ParsePix([]byte(src))
	if err != nil {
		panic(err)
	}
	return s
}

// FrameAt returns the sprite frame showing ms after the animation started,
// looping. A sprite without frames gives an empty image.
func FrameAt(s sprite.Sprite, ms int) sprite.Image {
	if len(s.Frames) == 0 {
		return sprite.Image{}
	}
	total := 0
	for _, d := range s.DelaysMs {
		total += d
	}
	if total <= 0 || len(s.DelaysMs) != len(s.Frames) {
		return s.Frames[0]
	}
	ms %= total
	if ms < 0 {
		ms += total
	}
	for i, d := range s.DelaysMs {
		if ms < d {
			return s.Frames[i]
		}
		ms -= d
	}
	return s.Frames[len(s.Frames)-1]
}
