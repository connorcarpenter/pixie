package awtrix

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestSettingsKeepUnknownKeys(t *testing.T) {
	in := `{"ATRANS":false,"TIM":true,"GAMMA":1.899999976,"OVERLAY":"clear","VOL":25}`
	s, err := ParseSettings([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if s.ATRANS == nil || *s.ATRANS || s.TIM == nil || !*s.TIM || s.DAT != nil {
		t.Fatalf("typed fields = %+v", s)
	}
	if len(s.Extra) != 3 {
		t.Errorf("extra = %v", s.Extra)
	}
	s.ATRANS = Bool(true)
	out, _ := json.Marshal(s)
	want := `{"ATRANS":true,"GAMMA":1.899999976,"OVERLAY":"clear","TIM":true,"VOL":25}`
	if string(out) != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}
}

func TestSettingsTypedFieldWinsOverExtra(t *testing.T) {
	s := Settings{BLOCKN: Bool(true), Extra: map[string]json.RawMessage{"BLOCKN": json.RawMessage("false")}}
	out, _ := json.Marshal(s)
	if string(out) != `{"BLOCKN":true}` {
		t.Errorf("got %s", out)
	}
}

func TestZeroValuesAreSendable(t *testing.T) {
	out, _ := json.Marshal(AppSettings(false))
	if string(out) != `{"ATRANS":false,"BAT":false,"DAT":false,"HUM":false,"TEMP":false,"TIM":false}` {
		t.Errorf("got %s", out)
	}
}

func TestDevConfigRoundTrip(t *testing.T) {
	d, err := ParseDevConfig([]byte(`{"bootsound":"x","button_callback":"http://h/b/t","matrix":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if *d.ButtonCallback != "http://h/b/t" {
		t.Fatal(d)
	}
	d.ButtonCallback = nil
	out, _ := json.Marshal(d)
	if string(out) != `{"bootsound":"x","matrix":1}` {
		t.Errorf("got %s", out)
	}
	if e, err := ParseDevConfig(nil); err != nil || e.ButtonCallback != nil {
		t.Errorf("absent file: %+v %v", e, err)
	}
	if _, err := ParseDevConfig([]byte("{bad")); err == nil {
		t.Error("bad /dev.json accepted")
	}
}

func TestTimeConfigKeepsOtherKeys(t *testing.T) {
	c, err := ParseTimeConfig([]byte(`{"Timezone":"UTC0","NTP Server":"a","Hostname":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	c.Timezone = new(string)
	*c.Timezone = "MST7MDT,M3.2.0,M11.1.0"
	out, _ := json.Marshal(c)
	if string(out) != `{"Hostname":"x","NTP Server":"a","Timezone":"MST7MDT,M3.2.0,M11.1.0"}` {
		t.Errorf("got %s", out)
	}
}

func TestParseRealStats(t *testing.T) {
	data, err := os.ReadFile("testdata/stats.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseStats(data)
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != "0.98" || !strings.HasPrefix(s.UID, "awtrix_") || s.Temp == nil || s.Hum == nil || s.RAM == 0 || s.Signal >= 0 {
		t.Errorf("stats = %+v", s)
	}
	s, _ = ParseStats([]byte(`{"version":"0.98","temp":21.5}`))
	if s.Hum != nil || *s.Temp != 21.5 {
		t.Errorf("float temp, no hum: %+v", s)
	}
}

func TestDrawGoldens(t *testing.T) {
	cmds := []DrawCmd{
		Pixel{1, 2, 0xFF0000}, Line{0, 0, 31, 7, 0x00FF00}, Rect{1, 1, 4, 3, 0x0000FF},
		FillRect{0, 0, 2, 2, 0x010203}, Circle{5, 4, 3, 0xABCDEF}, FillCircle{5, 4, 2, 0xFFFFFF},
		Text{0, 1, "hi", 0x123456}, Bitmap{0, 0, 2, 1, []uint32{0xFF0000, 0}},
	}
	out, err := json.Marshal(cmds)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"dp":[1,2,"#FF0000"]},{"dl":[0,0,31,7,"#00FF00"]},{"dr":[1,1,4,3,"#0000FF"]},` +
		`{"df":[0,0,2,2,"#010203"]},{"dc":[5,4,3,"#ABCDEF"]},{"dfc":[5,4,2,"#FFFFFF"]},` +
		`{"dt":[0,1,"hi","#123456"]},{"db":[0,0,2,1,[16711680,0]]}]`
	if string(out) != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}
	if _, err := json.Marshal(Bitmap{0, 0, 2, 2, []uint32{1}}); err == nil {
		t.Error("short bitmap accepted")
	}
}

func fullFrame() Notification {
	pix := make([]uint32, 32*8)
	for i := range pix {
		pix[i] = uint32(i) * 0x010101
	}
	return Notification{Draw: []DrawCmd{Bitmap{0, 0, 32, 8, pix}}, Stack: Bool(false), Duration: Int(3), Wakeup: true}
}

func TestPoolCostGoldenForFullFrame(t *testing.T) {
	c, err := PoolCost(fullFrame())
	if err != nil {
		t.Fatal(err)
	}
	// root 16; "draw" member 16+4, its array 16, element object 16, "db"
	// member 16+2, db array 16, 4 ints 64, pixel array 16, 256 pixels 4096;
	// "stack" 16+5+16, "duration" 16+8+16, "wakeup" 16+6+16.
	if c != 4393 {
		t.Errorf("PoolCost(full frame) = %d, want 4393", c)
	}
	if err := CheckNotification(fullFrame()); err != nil {
		t.Error(err)
	}
	if _, err := Notify(fullFrame()); err != nil {
		t.Error(err)
	}
}

func TestNotifyRejectsOversizeDocuments(t *testing.T) {
	n := fullFrame()
	n.Draw = append(n.Draw, n.Draw[0])
	if _, err := Notify(n); err == nil {
		t.Error("two full frames accepted")
	}
	if err := CheckNotification(Notification{Text: strings.Repeat("x", 6000)}); err == nil {
		t.Error("6000-byte text accepted")
	}
}

func TestRequestBuilders(t *testing.T) {
	r, err := PostApp("message", CustomApp{Text: "hi", Save: Bool(true), PushIcon: Int(0)})
	if err != nil || r.Method != "POST" || r.Path != "/api/custom?name=message" || string(r.Body) != `{"text":"hi","pushIcon":0,"save":true}` {
		t.Errorf("PostApp = %+v %s %v", r, r.Body, err)
	}
	if _, err := PostApp("Bad Name", CustomApp{}); err == nil {
		t.Error("bad app name accepted")
	}
	if r := DeleteApp("x y"); r.Path != "/api/custom?name=x+y" || len(r.Body) != 0 {
		t.Errorf("DeleteApp = %+v", r)
	}
	if r := DeleteFile("/ICONS/a b.gif"); r.Method != "DELETE" || r.Path != "/edit?path=%2FICONS%2Fa+b.gif" {
		t.Errorf("DeleteFile = %+v", r)
	}
	if r := WriteFile("/pixie.json", []byte("{}")); r.Upload == nil || r.Upload.Path != "/pixie.json" {
		t.Errorf("WriteFile = %+v", r)
	}
	if r, _ := Switch("message"); string(r.Body) != `{"name":"message"}` {
		t.Errorf("Switch body %s", r.Body)
	}
	if r := PlayRTTTL("x:d=4:c"); r.Path != "/api/rtttl" || string(r.Body) != "x:d=4:c" {
		t.Errorf("PlayRTTTL = %+v", r)
	}
}

func TestParseLoopAndList(t *testing.T) {
	names, err := ParseLoop([]byte(`{"Time":0,"message":2,"Date":1}`))
	if err != nil || !slices.Equal(names, []string{"Time", "Date", "message"}) {
		t.Errorf("ParseLoop = %v %v", names, err)
	}
	files, err := ParseList([]byte(`[{"type":"file","size":"10","name":"a.gif"},{"type":"dir","size":"0","name":"x"}]`))
	if err != nil || !slices.Equal(files, []string{"a.gif"}) {
		t.Errorf("ParseList = %v %v", files, err)
	}
}

func on(s Settings, k string) bool { return isOn(*s.builtin(k)) }

// apply writes a decision to the settings, as the adapter does.
func apply(cur Settings, d Decision) Settings {
	if d.Settings == nil {
		return cur
	}
	out := cur.Clone()
	out.ATRANS = d.Settings.ATRANS
	for _, k := range BuiltinApps {
		*out.builtin(k) = *d.Settings.builtin(k)
	}
	return out
}

// The three scenarios of commit e2b6cfd, plus the legacy seed.
func TestStopKeepsOtherOnlyAppAlone(t *testing.T) {
	s := AppSettings(true)
	m, found := Manifest{}, false
	step := func(name string, op Op) Decision {
		d := Decide(m, found, s, name, op)
		if d.WriteManifest {
			m, found = d.Manifest, true
		}
		s = apply(s, d)
		return d
	}
	if d := step("pixie", ShowOnly); !d.Reboot || on(s, "TIM") || *s.ATRANS {
		t.Fatalf("show only: %+v", d)
	}
	if d := step("message", ShowOnly); d.Reboot {
		t.Error("second only app rebooted although no built-in toggle changed")
	}
	step("message", Stop)
	if *s.ATRANS || on(s, "TIM") {
		t.Fatal("stopping message turned the built-in apps on while the demo is still the only app")
	}
	if d := step("pixie", Stop); !d.Reboot || !*s.ATRANS || !on(s, "BAT") {
		t.Fatal("stopping the last only app did not turn the built-in apps on")
	}
}

func TestStopOfSharedAppLeavesSettingsAlone(t *testing.T) {
	s := AppSettings(true)
	s.TEMP = Bool(false)
	d := Decide(Manifest{}, false, s, "message", ShowShared)
	if d.Settings != nil || !d.WriteManifest || len(d.Manifest.Only) != 0 {
		t.Fatalf("show shared: %+v", d)
	}
	d = Decide(d.Manifest, true, s, "message", Stop)
	if d.Settings != nil || d.WriteManifest || d.Reboot {
		t.Fatalf("stop shared: %+v", d)
	}
}

func TestStopOnClockWithoutManifestTurnsAppsOn(t *testing.T) {
	s := Settings{ATRANS: Bool(false), TIM: Bool(false)} // an older pixie demo
	d := Decide(Manifest{}, false, s, "message", ShowShared)
	if d.Settings != nil || !slices.Equal(d.Manifest.Only, []string{LegacyOnlyApp}) || !d.WriteManifest {
		t.Fatalf("shared message on a legacy clock: %+v", d)
	}
	d = Decide(d.Manifest, true, s, "pixie", Stop)
	if d.Settings == nil || !*d.Settings.ATRANS || !*d.Settings.TIM || !d.Reboot {
		t.Fatalf("stopping an older demo: %+v", d)
	}
}

func TestRotationOnlyChangeDoesNotReboot(t *testing.T) {
	s := AppSettings(false)
	s.ATRANS = Bool(true)
	if d := Decide(Manifest{}, true, s, "x", ShowOnly); d.Reboot {
		t.Error("only ATRANS changed, but the decision reboots")
	}
}

func TestAppNamesAndIcons(t *testing.T) {
	for _, n := range []string{"message", "pixie", "a", "snake_2-x", "abcdefghijklmnop"} {
		if ValidAppName(n) != nil {
			t.Errorf("%q rejected", n)
		}
	}
	for _, n := range []string{"", "Message", "a b", "abcdefghijklmnopq", "a/b", "ü"} {
		if ValidAppName(n) == nil {
			t.Errorf("%q accepted", n)
		}
	}
	icon := IconName("abcdefghijklmnop", []byte("GIF89a"))
	if len(IconPath(icon))-len("/ICONS/") > 31 || !strings.HasPrefix(icon, "abcdefghijklmnop-") {
		t.Errorf("icon %q too long or misnamed", icon)
	}
	if IconName("a", []byte("x")) == IconName("a", []byte("y")) {
		t.Error("different GIFs share an icon name")
	}
	for file, want := range map[string]bool{
		"message.gif": true, icon[len("abcdefghijklmnop")-len("message"):] + ".gif": false,
		"message-0123abcd.gif": true, "message-0123ABCD.gif": false, "message-x.gif": false,
		"messages.gif": false, "message-0123abcd.jpg": false, "message2-0123abcd.gif": false,
	} {
		if IsAppIcon("message", file) != want {
			t.Errorf("IsAppIcon(message, %q) = %v", file, !want)
		}
	}
}

func TestIsPixieCallback(t *testing.T) {
	for u, want := range map[string]bool{
		"http://10.0.0.2:7311/b/abc": true, "http://h/b/": true, "http://h/button": false,
		"": false, "/b/abc": false, "http://h/x/b/abc": false, "::bad": false,
	} {
		if IsPixieCallback(u) != want {
			t.Errorf("IsPixieCallback(%q) = %v", u, !want)
		}
	}
}

func TestManifestAndRunFileEncode(t *testing.T) {
	if string(Manifest{}.Encode()) != `{"only":[]}` {
		t.Error(string(Manifest{}.Encode()))
	}
	r := RunFile{RunID: "a", Phase: PhaseStarting, BlocknBefore: Bool(false)}
	got, err := ParseRunFile(r.Encode())
	if err != nil || got.CallbackBefore != nil || *got.BlocknBefore || got.Phase != PhaseStarting {
		t.Errorf("run file round trip: %+v %v", got, err)
	}
}
