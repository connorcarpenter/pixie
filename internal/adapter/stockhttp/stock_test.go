package stockhttp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/adapter/stockhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/stockhttp/stocktest"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

var ctx = context.Background()

func TestProbe(t *testing.T) {
	f := stocktest.NewStock()
	defer f.Close()
	if _, err := stockhttp.Probe(ctx, f.Host(), time.Second); err != nil {
		t.Fatal(err)
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<title>Router</title>"))
	}))
	defer other.Close()
	if _, err := stockhttp.Probe(ctx, strings.TrimPrefix(other.URL, "http://"), time.Second); !errors.Is(err, stockhttp.ErrNotStock) {
		t.Fatalf("err = %v", err)
	}
}

func TestInfoAndStatus(t *testing.T) {
	f := stocktest.NewStock()
	defer f.Close()
	c := stockhttp.New(f.Host())
	info, err := c.Info(ctx)
	if err != nil || info.Kind != port.KindStock || info.Version != "1.7.6" {
		t.Fatalf("info = %+v, %v", info, err)
	}
	st, err := c.Status(ctx)
	if err != nil || st.MAC != "C8:85:41:0E:C8:E5" || st.SSID != "Home Wifi" || st.StockZone != "0" {
		t.Fatalf("status = %+v, %v", st, err)
	}
}

func TestSetZoneKeepsOtherValues(t *testing.T) {
	f := stocktest.NewStock()
	defer f.Close()
	c := stockhttp.New(f.Host())
	c.Now = func() time.Time { return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC) }
	z, err := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetZone(ctx, z); err != nil {
		t.Fatal(err)
	}
	post := f.Posts[0]
	if post.Get("page") != "sys_setting" || post.Get("timezone") != "6" || post.Get("brightness") != "8" || post.Get("isNightMode") != "on" {
		t.Errorf("post = %v", post)
	}
	c.Now = func() time.Time { return time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC) }
	if err := c.SetZone(ctx, z); err != nil {
		t.Fatal(err)
	}
	if got := f.Posts[1].Get("timezone"); got != "7" {
		t.Errorf("summer timezone = %s, want 7 (UTC-6)", got)
	}
}

func TestSetFormat(t *testing.T) {
	f := stocktest.NewStock()
	defer f.Close()
	if err := stockhttp.New(f.Host()).SetFormat(ctx, port.USFormat); err != nil {
		t.Fatal(err)
	}
	p := f.Posts[0]
	if p.Get("timeStyle") != "0" || p.Get("dateFormat") != "0" || p.Get("isSundayFirstday") != "0" || p.Get("language") != "1" {
		t.Errorf("post = %v", p)
	}
}
