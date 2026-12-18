package stock

import (
	"net/url"
	"testing"
)

func TestParseFormReadsRealStockMarkup(t *testing.T) {
	page := `<select name='timezone' style='width: 120px' {c}><option value='0'>Auto Timezone</option><option value='26'>GMT-9:30<option value='6' selected >GMT-7</option></select>` +
		`<input class='mswitch mswitcha' type='checkbox' name='isNightMode' checked><input class='mswitch mswitcha' type='checkbox' name='isWeather' >`
	v := ParseForm(page)
	if v.Get("timezone") != "6" || v.Get("isNightMode") != "on" || v.Has("isWeather") {
		t.Errorf("values = %v", v)
	}
}

func TestSaveFormKeepsOtherValues(t *testing.T) {
	cur := url.Values{"timezone": {"13"}, "brightness": {"8"}, "isNightMode": {"on"}}
	body, err := url.ParseQuery(SaveForm(cur, map[string]string{"timezone": "6", "isSundayFirstday": "0"}))
	if err != nil {
		t.Fatal(err)
	}
	if body.Get("page") != "sys_setting" || body.Get("timezone") != "6" || body.Get("brightness") != "8" || body.Get("isNightMode") != "on" {
		t.Errorf("post = %v", body)
	}
	if cur.Get("timezone") != "13" {
		t.Error("SaveForm changed its input")
	}
	if CheckSaved(body, map[string]string{"timezone": "6"}) != nil || CheckSaved(body, map[string]string{"timezone": "7"}) == nil {
		t.Error("CheckSaved")
	}
}

func TestParseAbout(t *testing.T) {
	a, err := ParseAbout(`<p>Firmware Ver. <b>1.7.6</b></p><p>Connected to Home Wifi with IP 1.2.3.4</p><p>Mac Address C8:85</p>`)
	if err != nil || a.Version != "1.7.6" || a.SSID != "Home Wifi" || a.MAC != "C8:85" {
		t.Errorf("about = %+v, %v", a, err)
	}
	if _, err := ParseAbout("<p>nothing</p>"); err == nil {
		t.Error("page without version accepted")
	}
	if !IsStockPage("<html><head>"+Title) || IsStockPage("<title>Other</title>") {
		t.Error("IsStockPage")
	}
}

func TestZone(t *testing.T) {
	cases := map[int]string{-7 * 3600: "6", -6 * 3600: "7", 0: "13", 5*3600 + 1800: "30", 12*3600 + 2700: "36"}
	for off, want := range cases {
		if got, err := Zone(off); err != nil || got != want {
			t.Errorf("Zone(%d) = %q, %v; want %q", off, got, err, want)
		}
	}
	if _, err := Zone(14 * 3600); err == nil {
		t.Error("UTC+14 accepted")
	}
}
