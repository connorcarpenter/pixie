package tz

import (
	"testing"
	"time"
)

func TestFooter(t *testing.T) {
	data := []byte("TZif2...binary...\nMST7MDT,M3.2.0,M11.1.0\n")
	got, err := Footer(data)
	if err != nil || got != "MST7MDT,M3.2.0,M11.1.0" {
		t.Errorf("Footer = %q, %v", got, err)
	}
	for _, bad := range []string{"PNG", "TZif1 no footer", "TZif2\n\n"} {
		if _, err := Footer([]byte(bad)); err == nil {
			t.Errorf("Footer(%q) accepted", bad)
		}
	}
	z, err := FromTZif("America/Denver", data)
	if err != nil || z.Name != "America/Denver" || z.POSIX != "MST7MDT,M3.2.0,M11.1.0" {
		t.Errorf("FromTZif = %+v, %v", z, err)
	}
}

func utc(y int, m time.Month, d, h, min, s int) time.Time {
	return time.Date(y, m, d, h, min, s, 0, time.UTC)
}

func TestOffsets(t *testing.T) {
	cases := []struct {
		rule string
		at   time.Time
		want int
	}{
		// America/Denver 2026: DST from Mar 8 09:00 UTC to Nov 1 08:00 UTC.
		{"MST7MDT,M3.2.0,M11.1.0", utc(2026, 12, 7, 12, 0, 0), -7 * 3600},
		{"MST7MDT,M3.2.0,M11.1.0", utc(2026, 7, 1, 12, 0, 0), -6 * 3600},
		{"MST7MDT,M3.2.0,M11.1.0", utc(2026, 3, 8, 8, 59, 59), -7 * 3600},
		{"MST7MDT,M3.2.0,M11.1.0", utc(2026, 3, 8, 9, 0, 0), -6 * 3600},
		{"MST7MDT,M3.2.0,M11.1.0", utc(2026, 11, 1, 7, 59, 59), -6 * 3600},
		{"MST7MDT,M3.2.0,M11.1.0", utc(2026, 11, 1, 8, 0, 0), -7 * 3600},
		{"MST7MDT", utc(2026, 7, 1, 12, 0, 0), -6 * 3600}, // default US rule
		// Europe/London 2026: BST from Mar 29 01:00 UTC to Oct 25 01:00 UTC.
		{"GMT0BST,M3.5.0/1,M10.5.0", utc(2026, 3, 29, 0, 59, 59), 0},
		{"GMT0BST,M3.5.0/1,M10.5.0", utc(2026, 3, 29, 1, 0, 0), 3600},
		{"GMT0BST,M3.5.0/1,M10.5.0", utc(2026, 10, 25, 0, 59, 59), 3600},
		{"GMT0BST,M3.5.0/1,M10.5.0", utc(2026, 10, 25, 1, 0, 0), 0},
		// Australia/Sydney (southern): AEDT until Apr 5 2026 03:00 local
		// (16:00 UTC Apr 4), from Oct 4 2026 02:00 local (16:00 UTC Oct 3).
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", utc(2026, 1, 15, 0, 0, 0), 11 * 3600},
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", utc(2026, 4, 4, 15, 59, 59), 11 * 3600},
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", utc(2026, 4, 4, 16, 0, 0), 10 * 3600},
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", utc(2026, 10, 3, 15, 59, 59), 10 * 3600},
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", utc(2026, 10, 3, 16, 0, 0), 11 * 3600},
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", utc(2026, 12, 31, 14, 0, 0), 11 * 3600},
		// No DST, half hours, quoted names.
		{"UTC0", utc(2026, 7, 1, 0, 0, 0), 0},
		{"IST-5:30", utc(2026, 7, 1, 0, 0, 0), 5*3600 + 1800},
		{"<+0545>-5:45", utc(2026, 1, 1, 0, 0, 0), 5*3600 + 2700},
		{"<-03>3", utc(2026, 1, 1, 0, 0, 0), -3 * 3600},
		// Julian and 0-based days; Cuba-like /0 and negative times.
		{"XST5XDT,J60/2,J300/2", utc(2028, 3, 1, 6, 59, 59), -5 * 3600}, // J60 is Mar 1 even in a leap year
		{"XST5XDT,J60/2,J300/2", utc(2028, 3, 1, 7, 0, 0), -4 * 3600},
		{"XST5XDT,59/2,300/2", utc(2028, 2, 29, 7, 0, 0), -4 * 3600}, // day 59 is Feb 29 in 2028
		{"<-01>1<+00>,M3.5.0/-1,M10.5.0/0", utc(2026, 3, 29, 0, 0, 0), 0},
	}
	for _, c := range cases {
		z, err := NewZone("x", c.rule)
		if err != nil {
			t.Errorf("%s: %v", c.rule, err)
			continue
		}
		if got := z.OffsetSeconds(c.at); got != c.want {
			t.Errorf("%s at %v: offset %d, want %d", c.rule, c.at, got, c.want)
		}
	}
}

func TestParseRejectsBadRules(t *testing.T) {
	for _, bad := range []string{"", "M", "MST", "MST7MDT,M13.1.0,M11.1.0", "MST7MDT,M3.6.0,M11.1.0",
		"MST7MDT,M3.2.7,M11.1.0", "MST7MDT,M3.2.0", "MST7MDT,J0,J5", "MST7MDT,M3.2.0,M11.1.0x", "<ab>1", "MST25"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}
