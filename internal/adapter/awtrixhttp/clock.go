package awtrixhttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

// NTPServer is the time server SetZone writes when the clock has none.
const NTPServer = "pool.ntp.org"

// timeConfigPath holds the time zone and NTP server (F7).
const timeConfigPath = "/DoNotTouch.json"

// Clock is an AWTRIX 3 clock. It implements port.AppHost.
type Clock struct {
	T    Transport
	Host string
	// RebootDelay is the wait after /api/reboot before polling, and
	// PollInterval the time between polls.
	RebootDelay  time.Duration
	PollInterval time.Duration
}

var _ port.AppHost = (*Clock)(nil)

// New returns the client of the AWTRIX 3 clock at host (IP or IP:port).
func New(host string) *Clock {
	return &Clock{
		T:            Transport{Base: "http://" + host, HTTP: &http.Client{Timeout: 10 * time.Second}},
		Host:         host,
		RebootDelay:  5 * time.Second,
		PollInterval: 2 * time.Second,
	}
}

// ErrNotAwtrix means the host answered, but not as AWTRIX 3.
var ErrNotAwtrix = errors.New("not an AWTRIX 3 clock")

// Probe returns the clock at host if it runs AWTRIX 3.
func Probe(ctx context.Context, host string, timeout time.Duration) (*Clock, error) {
	c := New(host)
	c.T.HTTP.Timeout = timeout
	st, err := c.stats(ctx)
	if err != nil {
		return nil, err
	}
	if st.Version == "" {
		return nil, ErrNotAwtrix
	}
	c.T.HTTP.Timeout = 10 * time.Second
	return c, nil
}

func (c *Clock) stats(ctx context.Context) (awtrix.Stats, error) {
	data, err := c.T.Do(ctx, awtrix.GetStats())
	if err != nil {
		return awtrix.Stats{}, err
	}
	return awtrix.ParseStats(data)
}

func (c *Clock) settings(ctx context.Context) (awtrix.Settings, error) {
	data, err := c.T.Do(ctx, awtrix.GetSettings())
	if err != nil {
		return awtrix.Settings{}, err
	}
	return awtrix.ParseSettings(data)
}

func (c *Clock) postSettings(ctx context.Context, s awtrix.Settings) error {
	r, err := awtrix.PostSettings(s)
	if err != nil {
		return err
	}
	_, err = c.T.Do(ctx, r)
	return err
}

func (c *Clock) timeConfig(ctx context.Context) (awtrix.TimeConfig, error) {
	data, err := c.T.Do(ctx, awtrix.ReadFile(timeConfigPath))
	if err != nil {
		return awtrix.TimeConfig{}, err
	}
	return awtrix.ParseTimeConfig(data)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Info reads /api/stats and the time zone.
func (c *Clock) Info(ctx context.Context) (port.ClockInfo, error) {
	st, err := c.stats(ctx)
	if err != nil {
		return port.ClockInfo{}, err
	}
	info := port.ClockInfo{Kind: port.KindAwtrix, Version: st.Version, Host: c.Host, ID: st.UID, Name: st.UID}
	tc, err := c.timeConfig(ctx)
	if err != nil && !IsNotFound(err) {
		return port.ClockInfo{}, err
	}
	info.Zone = deref(tc.Timezone)
	return info, nil
}

// Status reads what health rates.
func (c *Clock) Status(ctx context.Context) (port.ClockStatus, error) {
	st, err := c.stats(ctx)
	if err != nil {
		return port.ClockStatus{}, err
	}
	tc, err := c.timeConfig(ctx)
	if err != nil && !IsNotFound(err) {
		return port.ClockStatus{}, err
	}
	return health.Status{
		Kind: health.KindAwtrix, Host: c.Host, Version: st.Version,
		UID: st.UID, Signal: st.Signal, Battery: st.Battery, Uptime: st.Uptime, RAM: st.RAM, App: st.App,
		Zone: deref(tc.Timezone), NTP: deref(tc.NTP),
	}, nil
}

// SetZone writes the POSIX rule (and an NTP server if none is set) to
// /DoNotTouch.json, keeping every other key, and restarts the clock so it
// reads them.
func (c *Clock) SetZone(ctx context.Context, z tz.Zone) error {
	tc, err := c.timeConfig(ctx)
	if err != nil {
		return err
	}
	posix := z.POSIX
	tc.Timezone = &posix
	if deref(tc.NTP) == "" {
		ntp := NTPServer
		tc.NTP = &ntp
	}
	data, err := tc.MarshalJSON()
	if err != nil {
		return err
	}
	if _, err := c.T.Do(ctx, awtrix.WriteFile(timeConfigPath, data)); err != nil {
		return err
	}
	return c.Reboot(ctx)
}

// Format strings of SetFormat.
const (
	time12 = "%l:%M"
	time24 = "%H:%M"
	dateUS = "%m/%d/%y"
	dateEU = "%d.%m.%y"
)

// SetFormat writes the time, date and temperature format.
func (c *Clock) SetFormat(ctx context.Context, f port.DisplayFormat) error {
	tf, df := time24, dateEU
	if f.Hour12 {
		tf = time12
	}
	if f.MonthFirst {
		df = dateUS
	}
	return c.postSettings(ctx, awtrix.Settings{
		TMODE:   awtrix.Int(1),
		TFORMAT: &tf,
		DFORMAT: &df,
		CEL:     awtrix.Bool(!f.Fahrenheit),
		SOM:     awtrix.Bool(f.WeekStartsMonday),
	})
}

// Reboot restarts the clock and returns when /api/stats answers again.
// The clock restarts 200 ms after it sends the headers, so the body is
// not read.
func (c *Clock) Reboot(ctx context.Context) error {
	if err := c.T.DoHeaders(ctx, awtrix.Reboot()); err != nil {
		return err
	}
	if !sleep(ctx, c.RebootDelay) {
		return ctx.Err()
	}
	for {
		tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, err := c.stats(tctx)
		cancel()
		if err == nil {
			return nil
		}
		if !sleep(ctx, c.PollInterval) {
			return fmt.Errorf("%w (last error: %v)", ctx.Err(), err)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// listIcons returns the file names in /ICONS.
func (c *Clock) listIcons(ctx context.Context) ([]string, error) {
	data, err := c.T.Do(ctx, awtrix.ListDir("/ICONS"))
	if err != nil {
		return nil, err
	}
	return awtrix.ParseList(data)
}

// deleteIcons deletes the icons of app other than keep.
func (c *Clock) deleteIcons(ctx context.Context, app, keep string) error {
	names, err := c.listIcons(ctx)
	if err != nil {
		return err
	}
	for _, n := range names {
		if n == keep+".gif" || !awtrix.IsAppIcon(app, n) {
			continue
		}
		if _, err := c.T.Do(ctx, awtrix.DeleteFile("/ICONS/"+n)); err != nil && !IsNotFound(err) {
			return err
		}
	}
	return nil
}

// manifest reads /pixie.json; found is false only on 404.
func (c *Clock) manifest(ctx context.Context) (awtrix.Manifest, bool, error) {
	data, err := c.T.Do(ctx, awtrix.ReadFile(awtrix.ManifestPath))
	if IsNotFound(err) {
		return awtrix.Manifest{}, false, nil
	}
	if err != nil {
		return awtrix.Manifest{}, false, err
	}
	m, err := awtrix.ParseManifest(data)
	return m, true, err
}

// apply decides and writes the manifest and settings for op on name, and
// restarts the clock if a built-in app toggle changed (F10).
func (c *Clock) apply(ctx context.Context, name string, op awtrix.Op) error {
	m, found, err := c.manifest(ctx)
	if err != nil {
		return err
	}
	cur, err := c.settings(ctx)
	if err != nil {
		return err
	}
	d := awtrix.Decide(m, found, cur, name, op)
	if d.WriteManifest {
		if _, err := c.T.Do(ctx, awtrix.WriteFile(awtrix.ManifestPath, d.Manifest.Encode())); err != nil {
			return err
		}
	}
	if d.Settings != nil {
		if err := c.postSettings(ctx, *d.Settings); err != nil {
			return err
		}
	}
	if d.Reboot {
		return c.Reboot(ctx)
	}
	return nil
}

// style maps pixie's style onto the AWTRIX fields.
func style(s port.Style) (color string, rainbow bool, effect, overlay string, speed, textCase, repeat *int) {
	if s.ScrollSpeed > 0 {
		speed = awtrix.Int(s.ScrollSpeed)
	}
	if s.KeepCase {
		textCase = awtrix.Int(2)
	}
	if s.Repeat > 0 {
		repeat = awtrix.Int(s.Repeat)
	}
	return s.Color, s.Rainbow, s.Effect, s.Overlay, speed, textCase, repeat
}

// uploadIcon writes gif under its hash name and returns the name.
func (c *Clock) uploadIcon(ctx context.Context, app string, gif []byte) (string, error) {
	icon := awtrix.IconName(app, gif)
	if _, err := c.T.Do(ctx, awtrix.WriteFile(awtrix.IconPath(icon), gif)); err != nil {
		return "", err
	}
	return icon, nil
}

// ShowApp saves the app, with its icon under a hash name so the clock
// shows a changed icon without a reboot (§5.3), applies the only-app
// manifest, deletes the app's older icons and switches to the app.
func (c *Clock) ShowApp(ctx context.Context, a port.AppSpec) error {
	if err := awtrix.ValidAppName(a.Name); err != nil {
		return err
	}
	app := awtrix.CustomApp{Text: a.Text, Save: awtrix.Bool(true)}
	app.Color, app.Rainbow, app.Effect, app.Overlay, app.ScrollSpeed, app.TextCase, app.Repeat = style(a.Style)
	if a.Icon != nil {
		icon, err := c.uploadIcon(ctx, a.Name, a.Icon)
		if err != nil {
			return err
		}
		app.Icon = icon
	}
	r, err := awtrix.PostApp(a.Name, app)
	if err != nil {
		return err
	}
	if _, err := c.T.Do(ctx, r); err != nil {
		return err
	}
	op := awtrix.ShowShared
	if a.Only {
		op = awtrix.ShowOnly
	}
	if err := c.apply(ctx, a.Name, op); err != nil {
		return err
	}
	if err := c.deleteIcons(ctx, a.Name, app.Icon); err != nil {
		return err
	}
	sw, err := awtrix.Switch(a.Name)
	if err != nil {
		return err
	}
	_, err = c.T.Do(ctx, sw)
	return err
}

// StopApp removes the app and its icons, and turns rotation and the
// built-in apps on again if it was the last only app. It does nothing to
// an app that is not there.
func (c *Clock) StopApp(ctx context.Context, name string) error {
	if _, err := c.T.Do(ctx, awtrix.DeleteApp(name)); err != nil {
		return err
	}
	if err := c.apply(ctx, name, awtrix.Stop); err != nil {
		return err
	}
	return c.deleteIcons(ctx, name, "")
}

// ListApps returns the custom apps in rotation.
func (c *Clock) ListApps(ctx context.Context) ([]port.AppInfo, error) {
	data, err := c.T.Do(ctx, awtrix.GetLoop())
	if err != nil {
		return nil, err
	}
	names, err := awtrix.ParseLoop(data)
	if err != nil {
		return nil, err
	}
	m, _, err := c.manifest(ctx)
	if err != nil {
		return nil, err
	}
	icons, err := c.listIcons(ctx)
	if err != nil && !IsNotFound(err) {
		return nil, err
	}
	var out []port.AppInfo
	for _, n := range names {
		only := slices.Contains(m.Only, n)
		pixie := only || n == awtrix.LegacyOnlyApp || slices.ContainsFunc(icons, func(f string) bool {
			return f != n+".gif" && awtrix.IsAppIcon(n, f)
		})
		out = append(out, port.AppInfo{Name: n, Pixie: pixie, Only: only})
	}
	return out, nil
}

// noteApp names the icons of notifications.
const noteApp = "pixienote"

// Notify shows a one-off notification. Its icon is uploaded under a hash
// name; older notification icons are deleted.
func (c *Clock) Notify(ctx context.Context, n port.NoteSpec) error {
	note := awtrix.Notification{Text: n.Text, Hold: n.Hold, RTTTL: n.RTTTL, Sound: n.Sound}
	note.Color, note.Rainbow, note.Effect, note.Overlay, note.ScrollSpeed, note.TextCase, note.Repeat = style(n.Style)
	if n.Duration > 0 {
		note.Duration = awtrix.Int(n.Duration)
	}
	if n.Icon != nil {
		icon, err := c.uploadIcon(ctx, noteApp, n.Icon)
		if err != nil {
			return err
		}
		note.Icon = icon
		if err := c.deleteIcons(ctx, noteApp, icon); err != nil {
			return err
		}
	}
	r, err := awtrix.Notify(note)
	if err != nil {
		return err
	}
	_, err = c.T.Do(ctx, r)
	return err
}
