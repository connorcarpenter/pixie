package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie"
	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp/awtrixtest"
	"github.com/connorcarpenter/pixie/internal/adapter/esptool"
	"github.com/connorcarpenter/pixie/internal/adapter/stockhttp/stocktest"
	"github.com/connorcarpenter/pixie/internal/adapter/systime"
	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/core/scene"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

// recRunner records esptool runs; the first bad Watch calls fail.
type recRunner struct {
	calls []string
	bad   int
}

func (r *recRunner) Run(_ context.Context, name string, args ...string) error {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	return nil
}

func (r *recRunner) Watch(_ context.Context, _, name string, args ...string) (bool, error) {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if r.bad > 0 {
		r.bad--
		return true, nil
	}
	return false, nil
}

// fixedTime is the real clock for sleeping, with a fixed Now.
type fixedTime struct{ systime.Time }

func (fixedTime) Now() time.Time { return time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC) }

// fixture is an App with fake adapters and the fakes behind them.
type fixture struct {
	*App
	out    *bytes.Buffer
	runner *recRunner
	usb    []string
	open   bool
	sys    *porttest.Sys
	disc   *porttest.Discoverer
	config *porttest.Config
	live   *liveRuns
}

// liveRuns is a fake port.LiveCheck: the URLs in it are live.
type liveRuns struct{ urls map[string]bool }

func (l *liveRuns) Alive(_ context.Context, url string) bool { return l.urls[url] }

// userFiles is a fake port.UserFiles.
type userFiles struct{ icons map[string][]byte }

func (u userFiles) Icons() (map[string][]byte, error) { return u.icons, nil }
func (userFiles) IconDir() string                     { return "/home/ben/.config/pixie/icons" }
func (userFiles) ReadFile(p string) ([]byte, error)   { return os.ReadFile(p) }

func denver(t *testing.T) tz.Zone {
	t.Helper()
	z, err := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func testApp(t *testing.T, input string) *fixture {
	t.Helper()
	f := &fixture{
		out:    &bytes.Buffer{},
		runner: &recRunner{},
		usb:    []string{"/dev/ttyUSB0"},
		open:   true,
		sys:    &porttest.Sys{Tools: map[string]bool{"esptool": true}, Name: "ben", Groups: map[string]bool{"dialout": true}},
		disc:   &porttest.Discoverer{},
		config: &porttest.Config{},
		live:   &liveRuns{urls: map[string]bool{}},
	}
	flasher := esptool.Flasher{
		Runner:    f.runner,
		CanOpen:   func(string) bool { return f.open },
		FindPorts: func() []string { return f.usb },
		Out:       f.out,
		Tries:     10,
	}
	tm := fixedTime{}
	f.App = &App{
		In:      bufio.NewReader(strings.NewReader(input)),
		Out:     f.out,
		Sys:     f.sys,
		Flasher: flasher,
		Opener: Opener(tm, func(c *awtrixhttp.Clock) {
			c.RebootDelay, c.PollInterval = 0, 10*time.Millisecond
		}),
		Disc:        f.disc,
		Config:      f.config,
		Zones:       porttest.Zones{Here: denver(t)},
		Time:        tm,
		TimeAPI:     &porttest.TimeAPI{},
		Live:        f.live,
		Files:       userFiles{},
		Icons:       builtinIcons(t),
		OpenBrowser: func(string) error { return nil },
		FindTimeout: 2 * time.Second,
		StockParts:  func() []port.Part { return []port.Part{{Offset: 0, Name: "stock.bin", Data: []byte("s")}} },
		AwtrixParts: func() []port.Part {
			return []port.Part{{Offset: 0x1000, Name: "b.bin", Data: []byte("b")}, {Offset: 0x10000, Name: "a.bin", Data: []byte("a")}}
		},
	}
	return f
}

func builtinIcons(t *testing.T) map[string][]byte {
	t.Helper()
	icons, err := pixie.IconFiles()
	if err != nil {
		t.Fatal(err)
	}
	return icons
}

func run(app *App, args ...string) error {
	root := NewRoot(app)
	root.SetArgs(args)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	return root.ExecuteContext(context.Background())
}

func TestFlashStockWritesFullImage(t *testing.T) {
	f := testApp(t, "yes\n")
	if err := run(f.App, "flash"); err != nil {
		t.Fatal(err)
	}
	r := f.runner
	if len(r.calls) != 1 || !strings.HasPrefix(r.calls[0], "esptool --port /dev/ttyUSB0 --baud 115200 --no-stub write-flash 0x0 ") {
		t.Errorf("calls = %v", r.calls)
	}
	if !strings.Contains(f.out.String(), "WARNING: This replaces the firmware") || !strings.Contains(f.out.String(), "Next step: pixie setup\n") {
		t.Errorf("output:\n%s", f.out)
	}
}

func TestFlashAwtrixWritesPartsWithoutEraseAndHonorsFlags(t *testing.T) {
	f := testApp(t, "")
	if err := run(f.App, "flash", "--awtrix3", "--yes", "--port", "/dev/ttyUSB7", "--stub", "--baud", "460800"); err != nil {
		t.Fatal(err)
	}
	r := f.runner
	if len(r.calls) != 1 || strings.Contains(r.calls[0], "erase") {
		t.Fatalf("calls = %v", r.calls)
	}
	if w := r.calls[0]; !strings.HasPrefix(w, "esptool --port /dev/ttyUSB7 --baud 460800 write-flash 0x1000 ") || !strings.Contains(w, " 0x10000 ") {
		t.Errorf("write call = %s", w)
	}
	if !strings.Contains(f.out.String(), "pixie setup --awtrix3") {
		t.Errorf("output:\n%s", f.out)
	}
}

func TestFlashRetriesUpToTenTimes(t *testing.T) {
	f := testApp(t, "yes\n")
	f.runner.bad = 9
	if err := run(f.App, "flash"); err != nil || len(f.runner.calls) != 10 || !strings.Contains(f.out.String(), "try 9 of 10") {
		t.Errorf("err=%v calls=%d output:\n%s", err, len(f.runner.calls), f.out)
	}
	f = testApp(t, "yes\n")
	f.runner.bad = 10
	if err := run(f.App, "flash"); err == nil || !strings.Contains(err.Error(), "10 tries") {
		t.Errorf("err = %v", err)
	}
}

func TestFlashUsesSGWhenSessionLacksDialout(t *testing.T) {
	f := testApp(t, "yes\n")
	f.open = false
	if err := run(f.App, "flash"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.runner.calls[0], "sg dialout -c esptool '--port'") {
		t.Errorf("calls = %v", f.runner.calls)
	}
}

func TestFlashRefusesWithoutConfirmationOrPrerequisites(t *testing.T) {
	f := testApp(t, "no\n")
	if err := run(f.App, "flash"); err == nil || len(f.runner.calls) != 0 {
		t.Errorf("err=%v calls=%v", err, f.runner.calls)
	}
	f = testApp(t, "yes\n")
	f.sys.Tools = nil
	if err := run(f.App, "flash"); err == nil || !strings.Contains(err.Error(), "doctor --fix") {
		t.Errorf("err = %v", err)
	}
	f = testApp(t, "yes\n")
	f.usb = nil
	if err := run(f.App, "flash"); err == nil || !strings.Contains(err.Error(), "data cable") {
		t.Errorf("err = %v", err)
	}
	f = testApp(t, "yes\n")
	f.usb = []string{"/dev/ttyUSB0", "/dev/ttyUSB1"}
	if err := run(f.App, "flash"); err == nil || !strings.Contains(err.Error(), "--port") {
		t.Errorf("err = %v", err)
	}
}

func TestSetupAwtrixSetsTimeRebootsAndAppliesFormat(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "\n")
	if err := run(f.App, "setup", "--awtrix3", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	var cfg map[string]any
	json.Unmarshal(c.Files["/DoNotTouch.json"], &cfg)
	if cfg["Timezone"] != "MST7MDT,M3.2.0,M11.1.0" || cfg["NTP Server"] != "de.pool.ntp.org" || c.Reboots != 1 {
		t.Errorf("cfg=%v reboots=%d", cfg, c.Reboots)
	}
	s := c.Settings
	if s["TFORMAT"] != "%l:%M" || s["DFORMAT"] != "%m/%d/%y" || s["CEL"] != false || s["SOM"] != false || s["TMODE"] != 1.0 {
		t.Errorf("settings = %v", s)
	}
	if !strings.Contains(f.out.String(), "awtrix_XXXXXX (password 12345678)") {
		t.Errorf("output:\n%s", f.out)
	}
	if len(f.config.C.Clocks) != 0 {
		t.Errorf("--ip changed the remembered clocks: %+v", f.config.C)
	}
}

func TestSetupAwtrixAppliesFormatWhenRebootResponseIsCut(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	c.RebootCut = true
	f := testApp(t, "\n")
	if err := run(f.App, "setup", "--awtrix3", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	if c.Reboots != 1 || c.Settings["TFORMAT"] != "%l:%M" {
		t.Errorf("reboots=%d settings=%v", c.Reboots, c.Settings)
	}
}

func TestSetupStockSetsOffsetZoneAndFormats(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "\n")
	if err := run(f.App, "setup", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	v := c.Values
	if v.Get("timezone") != "6" || v.Get("timeStyle") != "0" || v.Get("dateFormat") != "0" || v.Get("isSundayFirstday") != "0" || v.Get("brightness") != "8" {
		t.Errorf("values = %v", v)
	}
	o := f.out.String()
	if !strings.Contains(o, "U-CLOCK") || !strings.Contains(o, "UTC-7:00") || !strings.Contains(o, "worldtimeapi.org") {
		t.Errorf("output:\n%s", o)
	}
}

func TestSetupFailsWhenClockRunsOtherFirmware(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "\n")
	err := run(f.App, "setup", "--awtrix3", "--ip", c.Host())
	if err == nil || !strings.Contains(err.Error(), "stock") {
		t.Errorf("err = %v", err)
	}
}

func writeRobot(t *testing.T) (string, []byte) {
	t.Helper()
	data, err := scene.RobotCoke().Encode(mustArt(t))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "robot.gif")
	os.WriteFile(p, data, 0o644)
	return p, data
}

// demoIcon returns the uploaded demo GIF, at its hash-named path.
func demoIcon(c *awtrixtest.Awtrix) ([]byte, bool) {
	c.Lock()
	defer c.Unlock()
	for name, data := range c.Files {
		if strings.HasPrefix(name, "/ICONS/"+AppName+"-") && strings.HasSuffix(name, ".gif") {
			return data, true
		}
	}
	return nil, false
}

func TestDemoWithNameRendersSavedSceneAndShowsIt(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	p, _ := writeRobot(t)
	if err := run(f.App, "demo", p, "--name", "Katie", "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	gif, _ := demoIcon(c)
	s, ok, err := scene.Saved(gif)
	if err != nil || !ok || s.Text() != "Merry Christmas Katie!" {
		t.Errorf("uploaded scene = %+v ok=%v err=%v", s, ok, err)
	}
	if want := "/ICONS/" + awtrix.IconName(AppName, gif) + ".gif"; c.Files[want] == nil {
		t.Errorf("GIF not at %s", want)
	}
	if c.App != AppName || c.Settings["ATRANS"] != false {
		t.Errorf("app=%s ATRANS=%v", c.App, c.Settings["ATRANS"])
	}
}

func TestDemoWithoutNameUploadsGIFUnchanged(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	p, want := writeRobot(t)
	if err := run(f.App, "demo", p, "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	if got, _ := demoIcon(c); !bytes.Equal(got, want) {
		t.Error("GIF changed")
	}
}

func TestDemoNeedsAwtrixAndAGIF(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "")
	p, _ := writeRobot(t)
	if err := run(f.App, "demo", p, "--ip", c.Host()); err == nil || !strings.Contains(err.Error(), "flash --awtrix3") {
		t.Errorf("err = %v", err)
	}
	if err := run(f.App, "demo"); err == nil {
		t.Error("demo without a GIF path accepted")
	}
	if err := run(f.App, "demo", p, "--name", "Zoë", "--preview"); err == nil || !strings.Contains(err.Error(), "'ë'") {
		t.Errorf("err = %v", err)
	}
}

func TestDemoPreviewServesEmulatorWithName(t *testing.T) {
	f := testApp(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	var page string
	f.OpenBrowser = func(url string) error {
		defer cancel()
		resp, err := http.Get(url)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		page = string(b)
		return nil
	}
	p, _ := writeRobot(t)
	root := NewRoot(f.App)
	root.SetArgs([]string{"demo", p, "--name", "Katie", "--preview"})
	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page, "robot.gif - pixie emulator") || !strings.Contains(page, `new EventSource("/events")`) {
		t.Errorf("page does not look like the emulator: %.200s", page)
	}
}

func TestDoctorPrintsResults(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	f.Flasher = &porttest.Flasher{USB: []string{"/dev/ttyUSB0"}}
	if err := run(f.App, "doctor", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	if !strings.Contains(f.out.String(), "awtrix3 firmware 0.98 at "+c.Host()) {
		t.Errorf("output:\n%s", f.out)
	}
}

func TestDemoAsksWhichClockWhenSeveralAnswer(t *testing.T) {
	a, b := awtrixtest.NewAwtrix(), awtrixtest.NewAwtrix()
	defer a.Close()
	defer b.Close()
	f := testApp(t, "7\n2\n")
	f.Interactive = true
	f.disc.Hosts = []string{a.Host(), b.Host()}
	p, _ := writeRobot(t)
	if err := run(f.App, "demo", p); err != nil {
		t.Fatal(err)
	}
	first, second := a, b
	if b.Host() < a.Host() {
		first, second = b, a
	}
	if _, ok := demoIcon(second); !ok {
		t.Error("the second clock in the list did not get the GIF")
	}
	if _, ok := demoIcon(first); ok {
		t.Error("the first clock got the GIF")
	}
	o := f.out.String()
	if !strings.Contains(o, "More than one clock found") || !strings.Contains(o, "awtrix_test") || !strings.Contains(o, "Type a number from 1 to 2") {
		t.Errorf("output:\n%s", o)
	}
	if len(f.config.C.Clocks) != 1 || f.config.C.Clocks[0].Host != second.Host() {
		t.Errorf("chosen clock not remembered: %+v", f.config.C)
	}
}

func TestSeveralClocksWithoutTerminalNeedIP(t *testing.T) {
	a, b := awtrixtest.NewAwtrix(), awtrixtest.NewAwtrix()
	defer a.Close()
	defer b.Close()
	f := testApp(t, "\n")
	f.disc.Hosts = []string{a.Host(), b.Host()}
	err := run(f.App, "setup", "--awtrix3")
	if err == nil || !strings.Contains(err.Error(), "--ip") || !strings.Contains(err.Error(), a.Host()) {
		t.Errorf("err = %v", err)
	}
	if a.Reboots+b.Reboots != 0 {
		t.Error("setup changed a clock")
	}
}

func TestSetupPicksTheOnlyClockWithTheWantedFirmware(t *testing.T) {
	aw, st := awtrixtest.NewAwtrix(), stocktest.NewStock()
	defer aw.Close()
	defer st.Close()
	f := testApp(t, "\n")
	f.disc.Hosts = []string{aw.Host(), st.Host()}
	if err := run(f.App, "setup", "--awtrix3"); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	if aw.Reboots != 1 || len(st.Posts) != 0 {
		t.Errorf("awtrix reboots=%d stock posts=%d", aw.Reboots, len(st.Posts))
	}
}

func TestRememberedClockIsUsedWithoutSearching(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	f.disc.Replies = []string{c.Host()}
	p, _ := writeRobot(t)
	if err := run(f.App, "demo", p); err != nil {
		t.Fatal(err)
	}
	f.disc.Replies = nil
	if err := run(f.App, "demo", "stop"); err != nil {
		t.Fatal(err)
	}
	if f.disc.Broadcasts != 1 || f.disc.Scans != 0 {
		t.Errorf("searched the network: %d broadcasts, %d scans", f.disc.Broadcasts, f.disc.Scans)
	}
	if _, ok := demoIcon(c); ok {
		t.Error("stop did not reach the remembered clock")
	}
}

func TestDeviceHealthPrintsChecksAndFailsOnBadTime(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "")
	f.TimeAPI = &porttest.TimeAPI{Err: errors.New("down")}
	err := run(f.App, "device", "health", "--ip", c.Host())
	if err == nil || !strings.Contains(f.out.String(), "[ok  ] firmware        stock 1.7.6") || !strings.Contains(f.out.String(), "[FAIL] time source") {
		t.Errorf("err=%v output:\n%s", err, f.out)
	}
}

func TestDemoStopRemovesAppAndGIFAndRestoresRotation(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	p, _ := writeRobot(t)
	if err := run(f.App, "demo", p, "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	if err := run(f.App, "demo", "stop", "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Apps[AppName]; ok {
		t.Error("app still on the clock")
	}
	if _, ok := demoIcon(c); ok {
		t.Error("GIF still on the clock")
	}
	for _, k := range awtrix.BuiltinApps {
		if c.Settings[k] != true {
			t.Errorf("built-in app %s = %v after stop", k, c.Settings[k])
		}
	}
	if c.Settings["ATRANS"] != true || !strings.Contains(f.out.String(), "rotates its apps again") {
		t.Errorf("ATRANS=%v output:\n%s", c.Settings["ATRANS"], f.out)
	}
	if err := run(f.App, "demo", "stop", "--ip", c.Host()); err != nil {
		t.Errorf("second stop: %v", err)
	}
}

func TestDemoStopRefusesStockClock(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "demo", "stop", "--ip", c.Host()); err == nil || len(c.Posts) != 0 {
		t.Errorf("err=%v posts=%d", err, len(c.Posts))
	}
}

func TestMessageShowsTextWithHeartIcon(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "message", "Hi there", "--icon", "heart", "--rainbow", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	app := c.Apps[MessageApp]
	if app["text"] != "Hi there" || app["rainbow"] != true || !strings.HasPrefix(app["icon"].(string), MessageApp+"-") {
		t.Errorf("app = %v", app)
	}
	if err := run(f.App, "message", "x", "--rainbow", "--color", "#FF0000", "--ip", c.Host()); err == nil {
		t.Error("--rainbow with --color accepted")
	}
}

func mustArt(t *testing.T) scene.Art {
	t.Helper()
	art, err := pixie.SceneArt()
	if err != nil {
		t.Fatal(err)
	}
	return art
}

func TestNotifySendsNotification(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "notify", "Dinner", "--icon", "heart", "--rtttl", "d:d=8,o=5,b=180:c,e,g", "--hold", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	c.Lock()
	defer c.Unlock()
	if len(c.Notes) != 1 || c.Notes[0]["text"] != "Dinner" || c.Notes[0]["hold"] != true || c.Notes[0]["rtttl"] == nil {
		t.Errorf("notes = %v", c.Notes)
	}
	if !strings.HasPrefix(c.Notes[0]["icon"].(string), "pixienote-") {
		t.Errorf("icon = %v", c.Notes[0]["icon"])
	}
}

func TestNotifyRefusesStockClock(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "notify", "x", "--ip", c.Host()); err == nil || !strings.Contains(err.Error(), "flash --awtrix3") {
		t.Errorf("err = %v", err)
	}
}

func TestAppsListAndStop(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "message", "hi", "--icon", "heart", "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	c.Lock()
	c.Apps["weather"] = map[string]any{"text": "sun"}
	c.Loop = append(c.Loop, "weather")
	c.Unlock()
	if err := run(f.App, "apps", "list", "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	if o := f.out.String(); !strings.Contains(o, "message          (pixie)") || !strings.Contains(o, "weather") {
		t.Errorf("output:\n%s", o)
	}
	if err := run(f.App, "apps", "stop", "weather", "--ip", c.Host()); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("err = %v", err)
	}
	if err := run(f.App, "apps", "stop", "message", "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Apps["message"]; ok {
		t.Error("message still on the clock")
	}
}

func TestClocksListForgetRename(t *testing.T) {
	f := testApp(t, "")
	f.config.C = port.Config{Default: "a", Clocks: []port.RememberedClock{
		{Name: "a", Host: "10.0.0.2", Kind: port.KindAwtrix}, {Name: "b", Host: "10.0.0.3", Kind: port.KindStock}}}
	if err := run(f.App, "clocks"); err != nil {
		t.Fatal(err)
	}
	if o := f.out.String(); !strings.Contains(o, "* a ") || !strings.Contains(o, "  b ") || !strings.Contains(o, "10.0.0.3") {
		t.Errorf("output:\n%s", o)
	}
	if err := run(f.App, "clocks", "rename", "a", "kitchen"); err != nil {
		t.Fatal(err)
	}
	if err := run(f.App, "clocks", "forget", "b"); err != nil {
		t.Fatal(err)
	}
	if c := f.config.C; len(c.Clocks) != 1 || c.Clocks[0].Name != "kitchen" || c.Default != "kitchen" {
		t.Errorf("config = %+v", c)
	}
	if err := run(f.App, "clocks", "forget", "nope"); err == nil {
		t.Error("forgot an unknown clock")
	}
}

func TestIconsListAndShow(t *testing.T) {
	f := testApp(t, "")
	if err := run(f.App, "icons", "list"); err != nil {
		t.Fatal(err)
	}
	if o := f.out.String(); !strings.Contains(o, "heart") || !strings.Contains(o, "built-in") {
		t.Errorf("output:\n%s", o)
	}
	f.out.Reset()
	if err := run(f.App, "icons", "show", "heart"); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(f.out.String(), "\n"); len(lines) < 8 || len(lines[0]) != 8 {
		t.Errorf("art:\n%s", f.out)
	}
	if err := run(f.App, "icons", "show", "nope"); err == nil {
		t.Error("unknown icon shown")
	}
}

func writeRunFile(c *awtrixtest.Awtrix, alive string) {
	c.Lock()
	defer c.Unlock()
	c.Files["/pixie-run.json"] = []byte(`{"run_id":"r","owner":"pi:4242","alive":"` + alive + `","phase":"running"}`)
}

func TestLiveRunBlocksChangesButNotReads(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	writeRunFile(c, "http://pi:7311/b/t/alive")
	f.live.urls["http://pi:7311/b/t/alive"] = true
	err := run(f.App, "message", "hi", "--ip", c.Host())
	if err == nil || !strings.Contains(err.Error(), "pi:4242") {
		t.Errorf("err = %v", err)
	}
	if _, ok := c.Apps["message"]; ok {
		t.Error("message reached the clock")
	}
	if err := run(f.App, "apps", "list", "--ip", c.Host()); err != nil {
		t.Errorf("read-only command refused: %v", err)
	}
}

func TestLeftoverRunPrintsResetHint(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the liveness retry")
	}
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	writeRunFile(c, "http://pi:7311/b/t/alive")
	if err := run(f.App, "message", "hi", "--ip", c.Host()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.out.String(), "pixie run --reset") {
		t.Errorf("output:\n%s", f.out)
	}
}
