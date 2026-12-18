package porttest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Clock is a fake port.AppHost (and so port.Clock). Calls are recorded in
// Calls; set Err to make every call fail.
type Clock struct {
	mu      sync.Mutex
	Info_   port.ClockInfo
	Status_ port.ClockStatus
	Zone    *tz.Zone
	Format  *port.DisplayFormat
	Apps    []port.AppInfo
	Shown   map[string]port.AppSpec
	Notes   []port.NoteSpec
	Calls   []string
	Err     error
}

var _ port.AppHost = (*Clock)(nil)

func (c *Clock) call(name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Calls = append(c.Calls, name)
	return c.Err
}

func (c *Clock) Info(context.Context) (port.ClockInfo, error) {
	return c.Info_, c.call("Info")
}

func (c *Clock) Status(context.Context) (port.ClockStatus, error) {
	return c.Status_, c.call("Status")
}

func (c *Clock) SetZone(_ context.Context, z tz.Zone) error {
	if err := c.call("SetZone"); err != nil {
		return err
	}
	c.Zone = &z
	return nil
}

func (c *Clock) SetFormat(_ context.Context, f port.DisplayFormat) error {
	if err := c.call("SetFormat"); err != nil {
		return err
	}
	c.Format = &f
	return nil
}

func (c *Clock) ShowApp(_ context.Context, a port.AppSpec) error {
	if err := c.call("ShowApp " + a.Name); err != nil {
		return err
	}
	if c.Shown == nil {
		c.Shown = map[string]port.AppSpec{}
	}
	c.Shown[a.Name] = a
	return nil
}

func (c *Clock) StopApp(_ context.Context, name string) error {
	if err := c.call("StopApp " + name); err != nil {
		return err
	}
	delete(c.Shown, name)
	return nil
}

func (c *Clock) ListApps(context.Context) ([]port.AppInfo, error) {
	return c.Apps, c.call("ListApps")
}

func (c *Clock) Notify(_ context.Context, n port.NoteSpec) error {
	if err := c.call("Notify"); err != nil {
		return err
	}
	c.Notes = append(c.Notes, n)
	return nil
}

// StockClock wraps a Clock so it is only a port.Clock, like stock firmware.
// Only the Clock methods are forwarded.
type StockClock struct{ C *Clock }

var _ port.Clock = StockClock{}

func (s StockClock) Info(ctx context.Context) (port.ClockInfo, error) { return s.C.Info(ctx) }

func (s StockClock) Status(ctx context.Context) (port.ClockStatus, error) { return s.C.Status(ctx) }

func (s StockClock) SetZone(ctx context.Context, z tz.Zone) error { return s.C.SetZone(ctx, z) }

func (s StockClock) SetFormat(ctx context.Context, f port.DisplayFormat) error {
	return s.C.SetFormat(ctx, f)
}

// Opener is a fake port.ClockOpener over clocks keyed by host.
type Opener map[string]port.Clock

// Open returns the clock at t.Host.
func (o Opener) Open(_ context.Context, t port.Target) (port.Clock, error) {
	if c, ok := o[t.Host]; ok {
		return c, nil
	}
	return nil, fmt.Errorf("%s: no TC001 clock answers", t.Host)
}

// Display is a fake port.Display that keeps every frame.
type Display struct {
	mu      sync.Mutex
	Frames  []frame.Frame
	Stopped bool
	status  chan port.FrameStatus
}

var _ port.Display = (*Display)(nil)

// NewDisplay returns a Display with a buffered status channel.
func NewDisplay() *Display { return &Display{status: make(chan port.FrameStatus, 64)} }

func (d *Display) Frame(f frame.Frame) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Frames = append(d.Frames, f)
}

func (d *Display) Status() <-chan port.FrameStatus { return d.status }

// Report sends a status to the loop.
func (d *Display) Report(s port.FrameStatus) { d.status <- s }

func (d *Display) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Stopped = true
}

// Last returns the newest frame and whether there is one.
func (d *Display) Last() (frame.Frame, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.Frames) == 0 {
		return frame.Frame{}, false
	}
	return d.Frames[len(d.Frames)-1], true
}

// Input is a fake port.Input fed by the test.
type Input struct {
	Edges chan input.Edge
	Reset chan struct{}
}

var _ port.Input = (*Input)(nil)

// NewInput returns an Input with buffered channels.
func NewInput() *Input {
	return &Input{Edges: make(chan input.Edge, 64), Reset: make(chan struct{}, 8)}
}

func (i *Input) Raw() <-chan input.Edge  { return i.Edges }
func (i *Input) Resets() <-chan struct{} { return i.Reset }

// Sound is a fake port.Sound.
type Sound struct {
	mu     sync.Mutex
	Played []string
}

func (s *Sound) Play(r string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Played = append(s.Played, r)
}

// Sensors is a fake port.Sensors fed by the test.
type Sensors struct{ C chan port.Reading }

func (s *Sensors) Readings() <-chan port.Reading { return s.C }

// Log is a fake port.Log that keeps lines.
type Log struct {
	mu    sync.Mutex
	Lines []string
}

func (l *Log) Logf(_ port.Level, format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Lines = append(l.Lines, fmt.Sprintf(format, args...))
}

// Rand is a fake port.Rand returning its values in turn, then repeating
// the last.
type Rand struct {
	Values []uint64
	i      int
}

func (r *Rand) Uint64() uint64 {
	if len(r.Values) == 0 {
		return 0
	}
	v := r.Values[min(r.i, len(r.Values)-1)]
	r.i++
	return v
}

// Config is a fake port.ConfigStore.
type Config struct {
	mu  sync.Mutex
	C   port.Config
	Err error
}

func (c *Config) Load() (port.Config, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clone(c.C), c.Err
}

func (c *Config) Update(fn func(*port.Config) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Err != nil {
		return c.Err
	}
	n := clone(c.C)
	if err := fn(&n); err != nil {
		return err
	}
	c.C = n
	return nil
}

func clone(c port.Config) port.Config {
	n := port.Config{Default: c.Default, Clocks: append([]port.RememberedClock(nil), c.Clocks...)}
	if c.Data != nil {
		n.Data = map[string]string{}
		for k, v := range c.Data {
			n.Data[k] = v
		}
	}
	return n
}

// Zones is a fake port.ZoneSource.
type Zones struct {
	Here  tz.Zone
	Named map[string]tz.Zone
}

func (z Zones) Local() (tz.Zone, error) { return z.Here, nil }

func (z Zones) Lookup(name string) (tz.Zone, error) {
	if name == "" {
		return z.Here, nil
	}
	if v, ok := z.Named[name]; ok {
		return v, nil
	}
	return tz.Zone{}, fmt.Errorf("unknown time zone %q", name)
}

// RunHost is a fake port.RunHost holding the clock's state in memory.
type RunHost struct {
	mu       sync.Mutex
	Run      *port.RunState
	DevCB    *string // button_callback; nil: no key
	DevFile  bool    // /dev.json exists
	Backup   *string // backup's button_callback
	BackupOK bool
	HasBkKey bool
	Blockn   bool
	Reboots  int
	Calls    []string
	Err      error
	// FailOn fails calls whose name (as in Calls) is in it.
	FailOn map[string]bool
	// AfterWrite runs after each WriteRunFile (e.g. another run racing).
	AfterWrite func(h *RunHost)
}

var _ port.RunHost = (*RunHost)(nil)

func (h *RunHost) call(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Calls = append(h.Calls, name)
	if h.FailOn[name] {
		return ErrFake
	}
	return h.Err
}

func (h *RunHost) ReadRunFile(context.Context) (port.RunState, bool, error) {
	if err := h.call("ReadRunFile"); err != nil {
		return port.RunState{}, false, err
	}
	if h.Run == nil {
		return port.RunState{}, false, nil
	}
	return *h.Run, true, nil
}

func (h *RunHost) WriteRunFile(_ context.Context, s port.RunState) error {
	if err := h.call("WriteRunFile " + s.Phase); err != nil {
		return err
	}
	h.Run = &s
	if h.AfterWrite != nil {
		h.AfterWrite(h)
	}
	return nil
}

func (h *RunHost) DeleteRunFile(context.Context) error {
	if err := h.call("DeleteRunFile"); err != nil {
		return err
	}
	h.Run = nil
	return nil
}

func (h *RunHost) Callback(context.Context) (string, bool, error) {
	if err := h.call("Callback"); err != nil {
		return "", false, err
	}
	if h.DevCB == nil {
		return "", false, nil
	}
	return *h.DevCB, true, nil
}

func (h *RunHost) SetCallback(_ context.Context, cb *string) error {
	if err := h.call("SetCallback"); err != nil {
		return err
	}
	h.DevCB, h.DevFile = cb, true
	return nil
}

func (h *RunHost) BackupDevConfig(context.Context) error {
	if err := h.call("BackupDevConfig"); err != nil {
		return err
	}
	if !h.BackupOK {
		h.Backup, h.HasBkKey, h.BackupOK = h.DevCB, h.DevCB != nil, true
	}
	return nil
}

func (h *RunHost) BackupCallback(context.Context) (string, bool, bool, error) {
	if err := h.call("BackupCallback"); err != nil {
		return "", false, false, err
	}
	if !h.BackupOK || h.Backup == nil {
		return "", false, h.BackupOK, nil
	}
	return *h.Backup, true, true, nil
}

func (h *RunHost) DeleteDevBackup(context.Context) error {
	if err := h.call("DeleteDevBackup"); err != nil {
		return err
	}
	h.Backup, h.BackupOK, h.HasBkKey = nil, false, false
	return nil
}

func (h *RunHost) BlockNav(context.Context) (bool, error) { return h.Blockn, h.call("BlockNav") }

func (h *RunHost) SetBlockNav(_ context.Context, on bool) error {
	if err := h.call(fmt.Sprintf("SetBlockNav %v", on)); err != nil {
		return err
	}
	h.Blockn = on
	return nil
}

func (h *RunHost) Reboot(context.Context) error {
	if err := h.call("Reboot"); err != nil {
		return err
	}
	h.Reboots++
	return nil
}

// ErrFake is a ready-made error for Err fields.
var ErrFake = errors.New("fake failure")

// Discoverer is a fake port.Discoverer returning fixed addresses and
// counting calls.
type Discoverer struct {
	mu         sync.Mutex
	Replies    []string // Broadcast
	Hosts      []string // Scan
	Err        error
	Broadcasts int
	Scans      int
}

var _ port.Discoverer = (*Discoverer)(nil)

func (d *Discoverer) Broadcast(context.Context) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Broadcasts++
	return d.Replies, d.Err
}

func (d *Discoverer) Scan(context.Context) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Scans++
	return d.Hosts, d.Err
}

// Sys is a fake port.SysProbe. Tools lists the programs on PATH; Run
// records "name args" and calls OnRun.
type Sys struct {
	Tools  map[string]bool
	Name   string
	Groups map[string]bool // groups the user is in
	Closed map[string]bool // ports CanOpen refuses
	Runs   []string
	OnRun  func(name string, args []string) error
}

var _ port.SysProbe = (*Sys)(nil)

func (s *Sys) LookPath(name string) (string, error) {
	if s.Tools[name] {
		return "/usr/bin/" + name, nil
	}
	return "", fmt.Errorf("%s: not found", name)
}

func (s *Sys) User() string { return s.Name }

func (s *Sys) InGroup(group string) (bool, error) { return s.Groups[group], nil }

func (s *Sys) CanOpen(p string) bool { return !s.Closed[p] }

func (s *Sys) Run(_ context.Context, name string, args ...string) error {
	s.Runs = append(s.Runs, name+" "+strings.Join(args, " "))
	if s.OnRun != nil {
		return s.OnRun(name, args)
	}
	return nil
}

// Flasher is a fake port.Flasher.
type Flasher struct {
	USB    []string
	Writes []string // "port:part,part"
	Opts   []port.FlashOptions
	Err    error
}

var _ port.Flasher = (*Flasher)(nil)

func (f *Flasher) Ports() []string { return f.USB }

func (f *Flasher) Write(_ context.Context, p string, parts []port.Part, o port.FlashOptions) error {
	var names []string
	for _, pt := range parts {
		names = append(names, pt.Name)
	}
	f.Writes = append(f.Writes, p+":"+strings.Join(names, ","))
	f.Opts = append(f.Opts, o)
	return f.Err
}

// TimeAPI is a fake port.TimeAPI.
type TimeAPI struct{ Err error }

func (t TimeAPI) Check(context.Context) error { return t.Err }
