// Package health rates the state of a clock: pure checks from a typed
// Status read from the clock and an Env gathered on this computer.
package health

import (
	"fmt"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/stock"
	"github.com/connorcarpenter/pixie/internal/core/tz"
)

// Rating is the outcome class of one check.
type Rating int

const (
	OK Rating = iota
	Warn
	Fail
)

// Result is the outcome of one check.
type Result struct {
	Name   string
	Rating Rating
	Detail string
	Fixed  bool
}

// Firmware kinds.
const (
	KindStock  = "stock"
	KindAwtrix = "awtrix3"
)

// Status is what the clock reports, as typed raw values.
type Status struct {
	Kind    string
	Host    string
	Version string

	// AWTRIX 3
	UID     string
	Signal  int // dBm
	Battery int // percent
	Uptime  int64
	RAM     int // free bytes
	App     string
	Zone    string // POSIX rule
	NTP     string

	// stock
	SSID      string
	MAC       string
	StockZone string // time zone option value
}

// Env is what the checks need from this computer.
type Env struct {
	Zone       tz.Zone
	Now        time.Time
	TimeAPIErr error // nil: the stock firmware's time service answers
}

// TimeAPIName is the stock firmware's time service.
const TimeAPIName = "worldtimeapi.org"

// Check returns one result per health check.
func Check(s Status, e Env) []Result {
	if s.Kind == KindAwtrix {
		return checkAwtrix(s, e)
	}
	return checkStock(s, e)
}

func checkAwtrix(s Status, e Env) []Result {
	results := []Result{
		{Name: "firmware", Detail: fmt.Sprintf("AWTRIX 3 %s, %s at %s", s.Version, s.UID, s.Host)},
		Signal(s.Signal),
		Battery(s.Battery),
		{Name: "uptime", Detail: (time.Duration(s.Uptime) * time.Second).String()},
		Memory(s.RAM),
		{Name: "app", Detail: s.App},
	}
	zone := Result{Name: "time zone", Detail: s.Zone}
	if s.Zone != e.Zone.POSIX {
		zone.Rating = Fail
		zone.Detail = fmt.Sprintf("%s, but %s is %s; run pixie setup --awtrix3", s.Zone, e.Zone.Name, e.Zone.POSIX)
	}
	server := Result{Name: "time server", Detail: s.NTP}
	if s.NTP == "" {
		server.Rating, server.Detail = Fail, "none; run pixie setup --awtrix3"
	}
	return append(results, zone, server)
}

func checkStock(s Status, e Env) []Result {
	results := []Result{
		{Name: "firmware", Detail: fmt.Sprintf("stock %s at %s", s.Version, s.Host)},
		{Name: "wifi", Detail: fmt.Sprintf("%s, MAC %s", s.SSID, s.MAC)},
	}
	offset := e.Zone.OffsetSeconds(e.Now)
	minutes := offset % 3600 / 60
	if minutes < 0 {
		minutes = -minutes
	}
	label := fmt.Sprintf("UTC%+03d:%02d", offset/3600, minutes)
	zone := Result{Name: "time zone", Detail: fmt.Sprintf("%s (%s now)", label, e.Zone.Name)}
	if want, err := stock.Zone(offset); err != nil || s.StockZone != want {
		zone.Rating = Fail
		zone.Detail = fmt.Sprintf("not %s, the offset of %s now (daylight saving time can change it); run pixie setup", label, e.Zone.Name)
	}
	source := Result{Name: "time source", Detail: TimeAPIName + " answers"}
	if e.TimeAPIErr != nil {
		source.Rating = Fail
		source.Detail = fmt.Sprintf("%s does not answer (%v), so the clock time can be wrong; AWTRIX 3 uses NTP instead", TimeAPIName, e.TimeAPIErr)
	}
	return append(results, zone, source)
}

// Signal rates the Wi-Fi signal strength in dBm.
func Signal(dbm int) Result {
	r := Result{Name: "wifi signal", Detail: fmt.Sprintf("%d dBm, good", dbm)}
	switch {
	case dbm < -80:
		r.Rating, r.Detail = Warn, fmt.Sprintf("%d dBm, very weak; move the clock closer to the router", dbm)
	case dbm < -70:
		r.Rating, r.Detail = Warn, fmt.Sprintf("%d dBm, weak", dbm)
	}
	return r
}

// Battery rates the battery level in percent.
func Battery(pct int) Result {
	r := Result{Name: "battery", Detail: fmt.Sprintf("%d%%", pct)}
	if pct < 20 {
		r.Rating, r.Detail = Warn, fmt.Sprintf("%d%%, low; connect the USB power", pct)
	}
	return r
}

// Memory rates the free memory in bytes.
func Memory(free int) Result {
	r := Result{Name: "free memory", Detail: fmt.Sprintf("%d KB", free/1024)}
	if free < 30*1024 {
		r.Rating, r.Detail = Warn, fmt.Sprintf("%d KB, low; large GIFs can fail", free/1024)
	}
	return r
}
