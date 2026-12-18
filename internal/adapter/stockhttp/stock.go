// Package stockhttp is the clock adapter for the stock Ulanzi firmware:
// port.Clock over its settings web page.
package stockhttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/core/stock"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Clock is a clock with the stock firmware. It is only a port.Clock: the
// stock firmware runs no custom apps.
type Clock struct {
	Base string
	Host string
	HTTP *http.Client
	Now  func() time.Time // for the fixed UTC offset SetZone writes
}

var _ port.Clock = (*Clock)(nil)

// New returns the client of the stock clock at host.
func New(host string) *Clock {
	return &Clock{Base: "http://" + host, Host: host, HTTP: &http.Client{Timeout: 10 * time.Second}, Now: time.Now}
}

// ErrNotStock means the host answered, but not as the stock firmware.
var ErrNotStock = errors.New("not a TC001 clock")

// Probe returns the clock at host if it runs the stock firmware.
func Probe(ctx context.Context, host string, timeout time.Duration) (*Clock, error) {
	c := New(host)
	c.HTTP.Timeout = timeout
	page, err := c.get(ctx, "/")
	if err != nil {
		return nil, err
	}
	if !stock.IsStockPage(page) {
		return nil, ErrNotStock
	}
	c.HTTP.Timeout = 10 * time.Second
	return c, nil
}

func (c *Clock) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", path, resp.Status)
	}
	return string(body), nil
}

func (c *Clock) form(ctx context.Context) (url.Values, error) {
	page, err := c.get(ctx, "/")
	if err != nil {
		return nil, err
	}
	return stock.ParseForm(page), nil
}

func (c *Clock) about(ctx context.Context) (stock.About, error) {
	page, err := c.get(ctx, "/info")
	if err != nil {
		return stock.About{}, err
	}
	return stock.ParseAbout(page)
}

// save posts the settings form with the current values and the changes,
// and reads them back.
func (c *Clock) save(ctx context.Context, changes map[string]string) error {
	cur, err := c.form(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/", strings.NewReader(stock.SaveForm(cur, changes)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("save settings: %s", resp.Status)
	}
	got, err := c.form(ctx)
	if err != nil {
		return err
	}
	return stock.CheckSaved(got, changes)
}

// Info reads the About page.
func (c *Clock) Info(ctx context.Context) (port.ClockInfo, error) {
	a, err := c.about(ctx)
	if err != nil {
		return port.ClockInfo{}, err
	}
	return port.ClockInfo{Kind: port.KindStock, Version: a.Version, Host: c.Host}, nil
}

// Status reads the About page and the settings form.
func (c *Clock) Status(ctx context.Context) (port.ClockStatus, error) {
	a, err := c.about(ctx)
	if err != nil {
		return port.ClockStatus{}, err
	}
	f, err := c.form(ctx)
	if err != nil {
		return port.ClockStatus{}, err
	}
	return health.Status{Kind: health.KindStock, Host: c.Host, Version: a.Version, SSID: a.SSID, MAC: a.MAC, StockZone: f.Get("timezone")}, nil
}

// SetZone writes the zone's UTC offset now: the stock firmware has a
// fixed offset and does not follow daylight saving time.
func (c *Clock) SetZone(ctx context.Context, z tz.Zone) error {
	v, err := stock.Zone(z.OffsetSeconds(c.Now()))
	if err != nil {
		return err
	}
	return c.save(ctx, map[string]string{"timezone": v})
}

// SetFormat writes the closest format the stock firmware has: HH:mm time,
// MM/DD dates and Sunday as the first day. It cannot show 12-hour time or
// °F, so the format is otherwise ignored.
func (c *Clock) SetFormat(ctx context.Context, _ port.DisplayFormat) error {
	return c.save(ctx, map[string]string{"timeStyle": "0", "dateFormat": "0", "isSundayFirstday": "0"})
}
