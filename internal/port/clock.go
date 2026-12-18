// Package port holds the interfaces between use cases and adapters, in
// pixie's own value types (spec §4, §5.4). It has no implementations.
package port

import (
	"context"
	"errors"

	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/core/tz"
)

// Kind is the firmware of a clock.
type Kind string

const (
	KindStock  Kind = health.KindStock
	KindAwtrix Kind = health.KindAwtrix
)

// ClockInfo identifies a clock.
type ClockInfo struct {
	Kind    Kind
	Version string
	Host    string // address used to reach it (IP or IP:port)
	ID      string // AWTRIX uid; empty on stock firmware
	Name    string
	Zone    string // POSIX TZ rule set on the clock; empty on stock firmware
}

// ClockStatus is the raw state that health checks rate.
type ClockStatus = health.Status

// DisplayFormat is how the clock shows time, dates and temperature.
// Stock firmware cannot show 12-hour time or °F; its adapter writes the
// closest values it has (24-hour, MM/DD, Sunday first) and ignores those.
type DisplayFormat struct {
	Hour12           bool
	MonthFirst       bool
	Fahrenheit       bool
	WeekStartsMonday bool
}

// USFormat is the format that setup writes.
var USFormat = DisplayFormat{Hour12: true, MonthFirst: true, Fahrenheit: true}

// Clock is what both firmwares do. Adapters hide the differences.
type Clock interface {
	Info(ctx context.Context) (ClockInfo, error)
	Status(ctx context.Context) (ClockStatus, error)
	// SetZone sets the time zone. It may restart the clock and returns
	// when the clock answers again.
	SetZone(ctx context.Context, z tz.Zone) error
	SetFormat(ctx context.Context, f DisplayFormat) error
}

// Style holds the pixie-level look of text on the clock.
type Style struct {
	Color       string // #RRGGBB; empty: the clock's text color
	Rainbow     bool
	Effect      string
	Overlay     string
	ScrollSpeed int // percent of normal; 0: the clock's default
	KeepCase    bool
	Repeat      int // times the text scrolls; 0: the clock's default
}

// AppSpec is a saved app on the clock.
type AppSpec struct {
	Name  string
	Text  string
	Style Style
	Icon  []byte // GIF; nil: none
	Only  bool   // the only app: rotation and built-in apps off
}

// AppInfo is an app in rotation.
type AppInfo struct {
	Name  string
	Pixie bool // made by pixie (in pixie's manifest or a pixie name)
	Only  bool // in pixie's only-app list
}

// NoteSpec is a one-off notification.
type NoteSpec struct {
	Text     string
	Style    Style
	Icon     []byte // GIF; nil: none
	RTTTL    string
	Sound    string // name of a melody saved on the clock
	Hold     bool   // stays until dismissed with Select
	Duration int    // seconds; 0: the clock's default
}

// AppHost is firmware that runs saved apps (AWTRIX 3).
type AppHost interface {
	Clock
	ShowApp(ctx context.Context, a AppSpec) error
	StopApp(ctx context.Context, name string) error
	ListApps(ctx context.Context) ([]AppInfo, error)
	Notify(ctx context.Context, n NoteSpec) error
}

// Target is an address to open.
type Target struct {
	Host string
}

// ClockOpener identifies the firmware at an address and returns its Clock;
// for AWTRIX 3 the Clock is also an AppHost. It fails if the host is not a
// TC001 clock.
type ClockOpener interface {
	Open(ctx context.Context, t Target) (Clock, error)
}

// ErrNotClock means the host answered, but it is not a TC001 clock.
var ErrNotClock = errors.New("not a TC001 clock")

// OpenerFunc adapts a function to ClockOpener.
type OpenerFunc func(ctx context.Context, t Target) (Clock, error)

// Open calls f.
func (f OpenerFunc) Open(ctx context.Context, t Target) (Clock, error) { return f(ctx, t) }
