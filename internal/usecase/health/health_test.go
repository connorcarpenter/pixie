package health

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

var now = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

func denver(t *testing.T) tz.Zone {
	z, err := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func byName(rs []health.Result) map[string]health.Result {
	m := map[string]health.Result{}
	for _, r := range rs {
		m[r.Name] = r
	}
	return m
}

func awtrixStatus(zone, ntp string) port.ClockStatus {
	return port.ClockStatus{Kind: health.KindAwtrix, Host: "10.0.0.5", Version: "0.98", UID: "awtrix_test",
		Signal: -60, Battery: 92, Uptime: 3725, RAM: 100000, App: "Time", Zone: zone, NTP: ntp}
}

func TestAwtrixHealthy(t *testing.T) {
	c := &porttest.Clock{Status_: awtrixStatus("MST7MDT,M3.2.0,M11.1.0", "pool.ntp.org")}
	api := porttest.TimeAPI{Err: errors.New("must not be asked")}
	res, err := Check(context.Background(), c, denver(t), now, api)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Rating != health.OK {
			t.Errorf("%s: %+v", r.Name, r)
		}
	}
	m := byName(res)
	if m["firmware"].Detail != "AWTRIX 3 0.98, awtrix_test at 10.0.0.5" || m["uptime"].Detail != "1h2m5s" || m["time server"].Detail != "pool.ntp.org" {
		t.Errorf("results = %+v", res)
	}
}

func TestAwtrixWrongZoneAndNoServerFail(t *testing.T) {
	c := &porttest.Clock{Status_: awtrixStatus("CET-1CEST,M3.5.0,M10.5.0/3", "")}
	res, _ := Check(context.Background(), c, denver(t), now, porttest.TimeAPI{})
	m := byName(res)
	if m["time zone"].Rating != health.Fail || !strings.Contains(m["time zone"].Detail, "setup --awtrix3") || m["time server"].Rating != health.Fail {
		t.Errorf("zone=%+v server=%+v", m["time zone"], m["time server"])
	}
}

func stockStatus(zone string) port.ClockStatus {
	return port.ClockStatus{Kind: health.KindStock, Host: "10.0.0.6", Version: "1.7.6", SSID: "Home Wifi", MAC: "C8:85:41:0E:C8:E5", StockZone: zone}
}

func TestStockHealthyAndTimeServiceDown(t *testing.T) {
	c := porttest.StockClock{C: &porttest.Clock{Status_: stockStatus("6")}}
	m := byName(must(Check(context.Background(), c, denver(t), now, porttest.TimeAPI{})))
	for _, n := range []string{"firmware", "wifi", "time zone", "time source"} {
		if m[n].Rating != health.OK {
			t.Errorf("%s: %+v", n, m[n])
		}
	}
	if m["time zone"].Detail != "UTC-07:00 (America/Denver now)" {
		t.Errorf("results = %+v", m)
	}
	m = byName(must(Check(context.Background(), c, denver(t), now, porttest.TimeAPI{Err: errors.New("reset")})))
	if m["time source"].Rating != health.Fail || !strings.Contains(m["time source"].Detail, "reset") {
		t.Errorf("time source = %+v", m["time source"])
	}
}

func TestStockWrongOffsetFails(t *testing.T) {
	c := porttest.StockClock{C: &porttest.Clock{Status_: stockStatus("7")}}
	m := byName(must(Check(context.Background(), c, denver(t), now, porttest.TimeAPI{})))
	if m["time zone"].Rating != health.Fail || !strings.Contains(m["time zone"].Detail, "run pixie setup") {
		t.Errorf("time zone = %+v", m["time zone"])
	}
}

func TestStatusErrorIsReturned(t *testing.T) {
	c := &porttest.Clock{Err: porttest.ErrFake}
	if _, err := Check(context.Background(), c, denver(t), now, porttest.TimeAPI{}); !errors.Is(err, porttest.ErrFake) {
		t.Errorf("err = %v", err)
	}
}

func must(r []health.Result, err error) []health.Result {
	if err != nil {
		panic(err)
	}
	return r
}
