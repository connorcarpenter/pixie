// Package stock is the settings web page protocol of the stock Ulanzi
// firmware: form parsing and building, the About page, and the time zone
// option table. It does no IO.
package stock

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Title is in every page of the stock firmware.
const Title = "<title>Ulanzi Clock</title>"

// IsStockPage reports whether an HTML page comes from the stock firmware.
func IsStockPage(page string) bool { return strings.Contains(page, Title) }

var (
	selectRe   = regexp.MustCompile(`(?s)<select name='([^']+)'[^>]*>(.*?)</select>`)
	selectedRe = regexp.MustCompile(`<option value='([^']*)' selected`)
	tagRe      = regexp.MustCompile(`<[^>]*>`)
	versionRe  = regexp.MustCompile(`Firmware Ver\.\s+(\S+)`)
	ssidRe     = regexp.MustCompile(`Connected\s+to\s+(.+?)\s+with IP`)
	macRe      = regexp.MustCompile(`Mac Address\s+(\S+)`)
	checkboxRe = regexp.MustCompile(`<input class='mswitch[^']*' type='checkbox' name='([^']+)'\s*(checked)?`)
)

// ParseForm returns the current values of the settings form in a page.
func ParseForm(page string) url.Values {
	v := url.Values{}
	for _, m := range selectRe.FindAllStringSubmatch(page, -1) {
		if sel := selectedRe.FindStringSubmatch(m[2]); sel != nil {
			v.Set(m[1], sel[1])
		}
	}
	for _, m := range checkboxRe.FindAllStringSubmatch(page, -1) {
		if m[2] != "" {
			v.Set(m[1], "on")
		}
	}
	return v
}

// SaveForm returns the form body that saves the general settings: the
// current values with the changes applied.
func SaveForm(cur url.Values, changes map[string]string) string {
	v := url.Values{}
	for k, vals := range cur {
		v[k] = append([]string(nil), vals...)
	}
	v.Set("page", "sys_setting")
	for k, val := range changes {
		v.Set(k, val)
	}
	return v.Encode()
}

// CheckSaved returns an error when a value read back after a save is not
// the one written.
func CheckSaved(got url.Values, changes map[string]string) error {
	for k, val := range changes {
		if got.Get(k) != val {
			return fmt.Errorf("save settings: %s is %q after save, want %q", k, got.Get(k), val)
		}
	}
	return nil
}

// About is what the About page reports.
type About struct {
	Version string
	SSID    string
	MAC     string
}

// ParseAbout reads the About page (/info). Version is required; the other
// fields stay empty if missing.
func ParseAbout(page string) (About, error) {
	text := tagRe.ReplaceAllString(page, " ")
	var a About
	for _, f := range []struct {
		re  *regexp.Regexp
		dst *string
	}{{versionRe, &a.Version}, {ssidRe, &a.SSID}, {macRe, &a.MAC}} {
		if m := f.re.FindStringSubmatch(text); m != nil {
			*f.dst = m[1]
		}
	}
	if a.Version == "" {
		return About{}, fmt.Errorf("no firmware version on the About page")
	}
	return a, nil
}

// zones maps a UTC offset in minutes to the time zone option.
var zones = map[int]string{
	-720: "1", -660: "2", -600: "3", -570: "26", -540: "4", -480: "5", -420: "6",
	-360: "7", -300: "8", -240: "9", -210: "27", -180: "10", -120: "11", -60: "12",
	0: "13", 60: "14", 120: "15", 180: "16", 210: "28", 240: "17", 270: "29",
	300: "18", 330: "30", 345: "31", 360: "19", 390: "32", 420: "20", 480: "21",
	525: "33", 540: "22", 570: "34", 600: "23", 630: "35", 660: "24", 720: "25", 765: "36",
}

// Zone returns the time zone option for a UTC offset in seconds.
func Zone(offsetSeconds int) (string, error) {
	v, ok := zones[offsetSeconds/60]
	if !ok || offsetSeconds%60 != 0 {
		return "", fmt.Errorf("the stock firmware has no time zone for UTC%+.2f", float64(offsetSeconds)/3600)
	}
	return v, nil
}
