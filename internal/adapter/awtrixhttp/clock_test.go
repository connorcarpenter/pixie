package awtrixhttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp/awtrixtest"
	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

var ctx = context.Background()

func newClock(t *testing.T) (*awtrixtest.Awtrix, *awtrixhttp.Clock) {
	t.Helper()
	f := awtrixtest.NewAwtrix()
	t.Cleanup(f.Close)
	c := awtrixhttp.New(f.Host())
	c.RebootDelay, c.PollInterval = 0, 10*time.Millisecond
	return f, c
}

func rotationOn(f *awtrixtest.Awtrix) bool {
	f.Lock()
	defer f.Unlock()
	on := f.Settings["ATRANS"] == true
	for _, k := range awtrix.BuiltinApps {
		if v, ok := f.Settings[k]; ok && v != true {
			on = false
		}
	}
	return on
}

func TestProbe(t *testing.T) {
	f, _ := newClock(t)
	if _, err := awtrixhttp.Probe(ctx, f.Host(), time.Second); err != nil {
		t.Fatal(err)
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{}"))
	}))
	defer other.Close()
	if _, err := awtrixhttp.Probe(ctx, strings.TrimPrefix(other.URL, "http://"), time.Second); !errors.Is(err, awtrixhttp.ErrNotAwtrix) {
		t.Fatalf("other server: %v", err)
	}
}

func TestInfoAndStatus(t *testing.T) {
	f, c := newClock(t)
	info, err := c.Info(ctx)
	if err != nil || info.Kind != port.KindAwtrix || info.ID != "awtrix_test" || info.Version != "0.98" ||
		info.Zone != "CET-1CEST,M3.5.0,M10.5.0/3" || info.Host != f.Host() {
		t.Fatalf("info = %+v, %v", info, err)
	}
	st, err := c.Status(ctx)
	if err != nil || st.Signal != -55 || st.Battery != 92 || st.NTP != "de.pool.ntp.org" || st.App != "Time" {
		t.Fatalf("status = %+v, %v", st, err)
	}
}

func TestSetZoneKeepsOtherConfigAndReboots(t *testing.T) {
	f, c := newClock(t)
	z, err := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetZone(ctx, z); err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	json.Unmarshal(f.Files["/DoNotTouch.json"], &cfg)
	if cfg["Timezone"] != "MST7MDT,M3.2.0,M11.1.0" || cfg["NTP Server"] != "de.pool.ntp.org" {
		t.Errorf("cfg = %v", cfg)
	}
	if _, ok := cfg["Broker"]; !ok {
		t.Error("SetZone dropped the Broker key")
	}
	if f.Reboots != 1 {
		t.Errorf("reboots = %d", f.Reboots)
	}
}

func TestSetZoneAddsNTPServerWhenNone(t *testing.T) {
	f, c := newClock(t)
	f.Files["/DoNotTouch.json"] = []byte(`{"Timezone":"UTC0"}`)
	z, _ := tz.NewZone("UTC", "UTC0")
	if err := c.SetZone(ctx, z); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(f.Files["/DoNotTouch.json"]), awtrixhttp.NTPServer) {
		t.Errorf("cfg = %s", f.Files["/DoNotTouch.json"])
	}
}

func TestSetFormat(t *testing.T) {
	f, c := newClock(t)
	if err := c.SetFormat(ctx, port.USFormat); err != nil {
		t.Fatal(err)
	}
	s := f.Settings
	if s["TFORMAT"] != "%l:%M" || s["DFORMAT"] != "%m/%d/%y" || s["CEL"] != false || s["SOM"] != false || s["TMODE"] != 1.0 {
		t.Errorf("settings = %v", s)
	}
	if s["ATRANS"] != true {
		t.Error("SetFormat changed other settings")
	}
}

func TestShowOnlyAppTurnsOffRotationRebootsAndSwitches(t *testing.T) {
	f, c := newClock(t)
	gif := []byte("GIF89a-1")
	if err := c.ShowApp(ctx, port.AppSpec{Name: "pixie", Icon: gif, Only: true}); err != nil {
		t.Fatal(err)
	}
	icon := awtrix.IconName("pixie", gif)
	if string(f.Files[awtrix.IconPath(icon)]) != "GIF89a-1" {
		t.Errorf("icon not uploaded: %v", f.Icons())
	}
	if app := f.Apps["pixie"]; app["icon"] != icon || app["save"] != true {
		t.Errorf("app = %v", app)
	}
	if rotationOn(f) || f.Settings["ATRANS"] != false {
		t.Error("rotation still on")
	}
	if f.Reboots != 1 || f.App != "pixie" {
		t.Errorf("reboots=%d app=%s", f.Reboots, f.App)
	}
	if string(f.Files[awtrix.ManifestPath]) != `{"only":["pixie"]}` {
		t.Errorf("manifest = %s", f.Files[awtrix.ManifestPath])
	}
}

func TestChangedIconNeedsNoRebootAndOldIconsGo(t *testing.T) {
	f, c := newClock(t)
	f.Files["/ICONS/message.gif"] = []byte("legacy")
	f.Files["/ICONS/other.gif"] = []byte("someone else's")
	spec := port.AppSpec{Name: "message", Text: "hi", Icon: []byte("A"), Only: true}
	if err := c.ShowApp(ctx, spec); err != nil {
		t.Fatal(err)
	}
	reboots := f.Reboots
	spec.Icon = []byte("B")
	if err := c.ShowApp(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if f.Reboots != reboots {
		t.Errorf("icon change rebooted (%d → %d)", reboots, f.Reboots)
	}
	want := []string{awtrix.IconName("message", []byte("B")) + ".gif", "other.gif"}
	if got := f.Icons(); !slices.Equal(got, want) {
		t.Errorf("icons = %v, want %v", got, want)
	}
}

func TestSharedAppLeavesSettingsAlone(t *testing.T) {
	f, c := newClock(t)
	f.Settings["TEMP"] = false // the user turned the temperature app off
	if err := c.ShowApp(ctx, port.AppSpec{Name: "message", Text: "hi", Style: port.Style{Color: "#FF0000", KeepCase: true, ScrollSpeed: 50}}); err != nil {
		t.Fatal(err)
	}
	if f.Reboots != 0 {
		t.Errorf("reboots = %d", f.Reboots)
	}
	app := f.Apps["message"]
	if app["color"] != "#FF0000" || app["textCase"] != 2.0 || app["scrollSpeed"] != 50.0 || app["text"] != "hi" {
		t.Errorf("app = %v", app)
	}
	if err := c.StopApp(ctx, "message"); err != nil {
		t.Fatal(err)
	}
	if f.Settings["TEMP"] != false {
		t.Fatal("stopping a shared message turned the temperature app on")
	}
}

func TestStopKeepsOtherOnlyAppAlone(t *testing.T) {
	f, c := newClock(t)
	if err := c.ShowApp(ctx, port.AppSpec{Name: "pixie", Icon: []byte("G"), Only: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.ShowApp(ctx, port.AppSpec{Name: "message", Text: "hi", Only: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.StopApp(ctx, "message"); err != nil {
		t.Fatal(err)
	}
	if rotationOn(f) {
		t.Fatal("stopping message turned the built-in apps on while the demo is still the only app")
	}
	if err := c.StopApp(ctx, "pixie"); err != nil {
		t.Fatal(err)
	}
	if !rotationOn(f) {
		t.Fatal("stopping the last only app did not turn the built-in apps on")
	}
	if len(f.Icons()) != 0 {
		t.Errorf("icons left: %v", f.Icons())
	}
}

func TestStopOnClockWithoutManifestTurnsAppsOn(t *testing.T) {
	f, c := newClock(t)
	f.Settings["ATRANS"], f.Settings["TIM"] = false, false // an older pixie demo
	if err := c.ShowApp(ctx, port.AppSpec{Name: "message", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if f.Settings["TIM"] != false {
		t.Fatal("a shared message turned on the apps that an older demo turned off")
	}
	if err := c.StopApp(ctx, "pixie"); err != nil {
		t.Fatal(err)
	}
	if !rotationOn(f) {
		t.Fatal("stopping an older demo did not turn the built-in apps on")
	}
}

func TestManifestReadErrorAborts(t *testing.T) {
	f, c := newClock(t)
	f.Fail["GET "+awtrix.ManifestPath] = true
	err := c.ShowApp(ctx, port.AppSpec{Name: "message", Text: "hi", Only: true})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v", err)
	}
	if f.Settings["ATRANS"] != true {
		t.Error("settings changed after a failed manifest read")
	}
}

func TestShowAppRejectsBadName(t *testing.T) {
	_, c := newClock(t)
	if err := c.ShowApp(ctx, port.AppSpec{Name: "Bad Name"}); err == nil {
		t.Fatal("bad name accepted")
	}
}

func TestListApps(t *testing.T) {
	f, c := newClock(t)
	if err := c.ShowApp(ctx, port.AppSpec{Name: "message", Text: "hi", Icon: []byte("I"), Only: true}); err != nil {
		t.Fatal(err)
	}
	f.Apps["weather"] = map[string]any{"text": "sun"}
	f.Loop = append(f.Loop, "weather")
	apps, err := c.ListApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []port.AppInfo{{Name: "message", Pixie: true, Only: true}, {Name: "weather"}}
	if !slices.Equal(apps, want) {
		t.Errorf("apps = %+v", apps)
	}
}

func TestNotify(t *testing.T) {
	f, c := newClock(t)
	err := c.Notify(ctx, port.NoteSpec{Text: "hey", Icon: []byte("N1"), Hold: true, Duration: 5, RTTTL: "x:d=4:c", Style: port.Style{Rainbow: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Notify(ctx, port.NoteSpec{Text: "again", Icon: []byte("N2")}); err != nil {
		t.Fatal(err)
	}
	n := f.Notes[0]
	if n["text"] != "hey" || n["hold"] != true || n["duration"] != 5.0 || n["rtttl"] != "x:d=4:c" || n["rainbow"] != true || n["icon"] != awtrix.IconName("pixienote", []byte("N1")) {
		t.Errorf("note = %v", n)
	}
	if got := f.Icons(); !slices.Equal(got, []string{awtrix.IconName("pixienote", []byte("N2")) + ".gif"}) {
		t.Errorf("icons = %v", got)
	}
}

func TestNotifyReportsServerError(t *testing.T) {
	f, c := newClock(t)
	f.NotifyLimit = 10
	err := c.Notify(ctx, port.NoteSpec{Text: "a long notification text"})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v", err)
	}
}

func TestRebootSucceedsWhenClockRestartsBeforeBodyArrives(t *testing.T) {
	f, c := newClock(t)
	f.RebootCut = true
	if err := c.Reboot(ctx); err != nil {
		t.Fatal(err)
	}
	if f.Reboots != 1 {
		t.Errorf("reboots = %d", f.Reboots)
	}
}

func TestRebootReportsHTTPErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	err := awtrixhttp.New(strings.TrimPrefix(srv.URL, "http://")).Reboot(ctx)
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("err = %v", err)
	}
}

func TestRebootGivesUpWhenContextEnds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/reboot" {
			return
		}
		calls.Add(1)
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := awtrixhttp.New(strings.TrimPrefix(srv.URL, "http://"))
	c.RebootDelay, c.PollInterval = 0, 5*time.Millisecond
	tctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	err := c.Reboot(tctx)
	// The last poll may itself hit the deadline under load, so the last
	// error is a 503 or that timeout.
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "last error") || calls.Load() == 0 {
		t.Errorf("err = %v, calls = %d", err, calls.Load())
	}
}

func TestIsNotFound(t *testing.T) {
	_, c := newClock(t)
	_, err := c.T.Do(ctx, awtrix.ReadFile("/nope.json"))
	if !awtrixhttp.IsNotFound(err) {
		t.Errorf("err = %v", err)
	}
}
