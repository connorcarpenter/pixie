package health

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/tz"
)

func env(timeErr error) Env {
	z, err := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err != nil {
		panic(err)
	}
	return Env{Zone: z, Now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC), TimeAPIErr: timeErr}
}

func byName(results []Result) map[string]Result {
	m := map[string]Result{}
	for _, r := range results {
		m[r.Name] = r
	}
	return m
}

func awtrix() Status {
	return Status{Kind: KindAwtrix, Host: "10.0.0.5", Version: "0.98", UID: "awtrix_test", Signal: -55, Battery: 92,
		Uptime: 3725, RAM: 120000, App: "Time", Zone: "MST7MDT,M3.2.0,M11.1.0", NTP: "pool.ntp.org"}
}

func TestAwtrixHealthy(t *testing.T) {
	res := Check(awtrix(), env(nil))
	m := byName(res)
	for _, r := range res {
		if r.Rating != OK {
			t.Errorf("%s: %+v", r.Name, r)
		}
	}
	if m["firmware"].Detail != "AWTRIX 3 0.98, awtrix_test at 10.0.0.5" || m["battery"].Detail != "92%" ||
		m["uptime"].Detail != "1h2m5s" || m["time server"].Detail != "pool.ntp.org" || m["app"].Detail != "Time" {
		t.Errorf("results = %+v", res)
	}
}

func TestAwtrixWrongZoneAndNoServerFail(t *testing.T) {
	s := awtrix()
	s.Zone, s.NTP = "CET-1CEST,M3.5.0,M10.5.0/3", ""
	m := byName(Check(s, env(nil)))
	if m["time zone"].Rating != Fail || !strings.Contains(m["time zone"].Detail, "setup --awtrix3") || m["time server"].Rating != Fail {
		t.Errorf("zone=%+v server=%+v", m["time zone"], m["time server"])
	}
}

func stockStatus(zone string) Status {
	return Status{Kind: KindStock, Host: "10.0.0.6", Version: "1.7.6", SSID: "Home Wifi", MAC: "C8:85:41:0E:C8:E5", StockZone: zone}
}

func TestStockHealthyAndTimeServiceDown(t *testing.T) {
	m := byName(Check(stockStatus("6"), env(nil)))
	for _, n := range []string{"firmware", "wifi", "time zone", "time source"} {
		if m[n].Rating != OK {
			t.Errorf("%s: %+v", n, m[n])
		}
	}
	if m["wifi"].Detail != "Home Wifi, MAC C8:85:41:0E:C8:E5" || m["time zone"].Detail != "UTC-07:00 (America/Denver now)" {
		t.Errorf("results = %+v", m)
	}
	m = byName(Check(stockStatus("6"), env(errors.New("reset"))))
	if m["time source"].Rating != Fail || !strings.Contains(m["time source"].Detail, "reset") {
		t.Errorf("time source = %+v", m["time source"])
	}
}

func TestStockWrongOffsetFails(t *testing.T) {
	m := byName(Check(stockStatus("7"), env(nil)))
	if m["time zone"].Rating != Fail || !strings.Contains(m["time zone"].Detail, "run pixie setup") {
		t.Errorf("time zone = %+v", m["time zone"])
	}
}

func TestStockZoneFollowsDST(t *testing.T) {
	e := env(nil)
	e.Now = time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	if m := byName(Check(stockStatus("7"), e)); m["time zone"].Rating != OK {
		t.Errorf("summer: %+v", m["time zone"])
	}
}

func TestRatings(t *testing.T) {
	cases := []struct {
		r    Result
		want Rating
	}{
		{Signal(-55), OK}, {Signal(-75), Warn}, {Signal(-85), Warn},
		{Battery(20), OK}, {Battery(19), Warn},
		{Memory(30 * 1024), OK}, {Memory(29 * 1024), Warn},
	}
	for _, c := range cases {
		if c.r.Rating != c.want {
			t.Errorf("%s %q: rating %d, want %d", c.r.Name, c.r.Detail, c.r.Rating, c.want)
		}
	}
}
