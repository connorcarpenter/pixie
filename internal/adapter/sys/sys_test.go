package sys

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInGroup(t *testing.T) {
	gf := filepath.Join(t.TempDir(), "group")
	os.WriteFile(gf, []byte("plugdev:x:46:ben\ndialout:x:20:amy,ben\n"), 0o644)
	if in, _ := InGroup(gf, "dialout", "ben"); !in {
		t.Error("ben not found in dialout")
	}
	os.WriteFile(gf, []byte("plugdev:x:46:ben\ndialout:x:20:\n"), 0o644)
	if in, _ := InGroup(gf, "dialout", "ben"); in {
		t.Error("ben found in dialout")
	}
}

func needZones(t *testing.T) Zones {
	z := SystemZones()
	if _, err := os.Stat(filepath.Join(z.Dir, "America/Denver")); err != nil {
		t.Skip("no system zone database")
	}
	return z
}

func TestLookupByName(t *testing.T) {
	z, err := needZones(t).Lookup("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	if z.POSIX != "MST7MDT,M3.2.0,M11.1.0" || z.Name != "America/Denver" {
		t.Errorf("zone = %+v", z)
	}
	winter := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	if z.OffsetSeconds(winter) != -7*3600 || z.OffsetSeconds(summer) != -6*3600 {
		t.Errorf("offsets %d, %d", z.OffsetSeconds(winter), z.OffsetSeconds(summer))
	}
}

func TestLocalUsesSymlinkName(t *testing.T) {
	zs := needZones(t)
	link := filepath.Join(t.TempDir(), "localtime")
	if err := os.Symlink(filepath.Join(zs.Dir, "Europe/Berlin"), link); err != nil {
		t.Fatal(err)
	}
	zs.LocalFile = link
	z, err := zs.Lookup("")
	if err != nil || z.Name != "Europe/Berlin" || z.POSIX != "CET-1CEST,M3.5.0,M10.5.0/3" {
		t.Errorf("zone = %+v, err = %v", z, err)
	}
}

func TestLookupRejectsPathTraversalAndUnknownZones(t *testing.T) {
	zs := SystemZones()
	for _, bad := range []string{"../../etc/passwd", "/etc/passwd", "Mars/Olympus_Mons"} {
		if _, err := zs.Lookup(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// TestCoreRulesMatchSystemDatabase cross-checks core/tz's POSIX rule
// evaluation against Go's reading of the full TZif data, for every hour
// boundary of two years in a spread of zones (for future dates the TZif
// data is the footer rule, so both must agree).
func TestCoreRulesMatchSystemDatabase(t *testing.T) {
	zs := needZones(t)
	names := []string{
		"America/Denver", "America/New_York", "America/St_Johns", "America/Sao_Paulo",
		"Europe/London", "Europe/Berlin", "Europe/Dublin", "Atlantic/Azores",
		"Australia/Sydney", "Australia/Lord_Howe", "Pacific/Auckland", "Pacific/Chatham",
		"Asia/Kolkata", "Asia/Kathmandu", "Asia/Tehran", "America/Godthab", "Africa/Casablanca",
		"America/Santiago", "Pacific/Apia", "UTC",
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(zs.Dir, name))
		if err != nil {
			continue
		}
		z, err := zs.Lookup(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		loc, err := time.LoadLocationFromTZData(name, data)
		if err != nil {
			t.Fatal(err)
		}
		bad := 0
		for tm := time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC); tm.Year() < 2042; tm = tm.Add(30 * time.Minute) {
			_, want := tm.In(loc).Zone()
			if got := z.OffsetSeconds(tm); got != want {
				if bad++; bad <= 3 {
					t.Errorf("%s (%s) at %v: core %d, system %d", name, z.POSIX, tm, got, want)
				}
			}
		}
	}
}
