// Package tz is the POSIX TZ rule that AWTRIX 3 needs (e.g.
// "MST7MDT,M3.2.0,M11.1.0"): the footer of TZif files, a parser, and the
// UTC offset at a given time. It does no IO; adapter/sys reads zone files.
package tz

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Zone is a named time zone with its POSIX rule.
type Zone struct {
	Name  string // IANA name, or "Local"
	POSIX string
	rule  Rule
}

// NewZone parses the POSIX rule of a named zone.
func NewZone(name, posix string) (Zone, error) {
	r, err := Parse(posix)
	if err != nil {
		return Zone{}, err
	}
	return Zone{Name: name, POSIX: posix, rule: r}, nil
}

// FromTZif returns the zone of a TZif file (version 2 or later).
func FromTZif(name string, data []byte) (Zone, error) {
	rule, err := Footer(data)
	if err != nil {
		return Zone{}, err
	}
	return NewZone(name, rule)
}

// OffsetSeconds returns the UTC offset of the zone at t (seconds east).
func (z Zone) OffsetSeconds(t time.Time) int { return z.rule.Offset(t) }

// Footer returns the POSIX rule that TZif version 2 and later files store
// after the last newline pair.
func Footer(data []byte) (string, error) {
	if !bytes.HasPrefix(data, []byte("TZif")) {
		return "", errors.New("not a TZif zone file")
	}
	if len(data) < 2 || data[len(data)-1] != '\n' {
		return "", errors.New("the zone file has no POSIX rule")
	}
	body := data[:len(data)-1]
	i := bytes.LastIndexByte(body, '\n')
	if i < 0 || len(body)-i-1 == 0 {
		return "", errors.New("the zone file has no POSIX rule")
	}
	return string(body[i+1:]), nil
}

// Rule is a parsed POSIX TZ rule.
type Rule struct {
	Std, Dst       string
	StdOff, DstOff int // seconds east of UTC
	HasDst         bool
	Start, End     Change
}

// Change is a DST transition: a date rule and the local time of day.
type Change struct {
	Kind    byte // 'M' (month.week.day), 'J' (Julian, no Feb 29), 'n' (0-based day of year)
	M, W, D int
	N       int
	Secs    int // local wall time of the change, may be negative or > 24 h
}

// Parse parses a POSIX TZ rule.
func Parse(s string) (Rule, error) {
	p := &parser{s: s}
	var r Rule
	var err error
	if r.Std, err = p.name(); err != nil {
		return Rule{}, err
	}
	off, err := p.offset()
	if err != nil {
		return Rule{}, err
	}
	r.StdOff = -off
	if p.done() {
		return r, nil
	}
	r.HasDst = true
	if r.Dst, err = p.name(); err != nil {
		return Rule{}, err
	}
	r.DstOff = r.StdOff + 3600
	if !p.done() && p.peek() != ',' {
		if off, err = p.offset(); err != nil {
			return Rule{}, err
		}
		r.DstOff = -off
	}
	if p.done() {
		// No rule: the POSIX default (US rules).
		r.Start = Change{Kind: 'M', M: 3, W: 2, D: 0, Secs: 7200}
		r.End = Change{Kind: 'M', M: 11, W: 1, D: 0, Secs: 7200}
		return r, nil
	}
	for _, c := range []*Change{&r.Start, &r.End} {
		if !p.eat(',') {
			return Rule{}, p.errf("want ','")
		}
		if *c, err = p.change(); err != nil {
			return Rule{}, err
		}
	}
	if !p.done() {
		return Rule{}, p.errf("unexpected %q", p.s[p.i:])
	}
	return r, nil
}

type parser struct {
	s string
	i int
}

func (p *parser) done() bool { return p.i >= len(p.s) }
func (p *parser) peek() byte { return p.s[p.i] }
func (p *parser) eat(c byte) bool {
	if !p.done() && p.s[p.i] == c {
		p.i++
		return true
	}
	return false
}
func (p *parser) errf(format string, args ...any) error {
	return fmt.Errorf("time zone rule %q at %d: %s", p.s, p.i, fmt.Sprintf(format, args...))
}

func (p *parser) name() (string, error) {
	if p.eat('<') {
		j := strings.IndexByte(p.s[p.i:], '>')
		if j < 3 {
			return "", p.errf("bad quoted name")
		}
		n := p.s[p.i : p.i+j]
		p.i += j + 1
		return n, nil
	}
	start := p.i
	for !p.done() && (p.peek() >= 'A' && p.peek() <= 'Z' || p.peek() >= 'a' && p.peek() <= 'z') {
		p.i++
	}
	if p.i-start < 3 {
		return "", p.errf("want a zone name of 3 or more letters")
	}
	return p.s[start:p.i], nil
}

func (p *parser) num() (int, error) {
	start := p.i
	for !p.done() && p.peek() >= '0' && p.peek() <= '9' {
		p.i++
	}
	if start == p.i {
		return 0, p.errf("want a number")
	}
	return strconv.Atoi(p.s[start:p.i])
}

// hms parses [+-]hh[:mm[:ss]] as seconds, hours up to maxH.
func (p *parser) hms(maxH int) (int, error) {
	sign := 1
	if p.eat('-') {
		sign = -1
	} else {
		p.eat('+')
	}
	h, err := p.num()
	if err != nil {
		return 0, err
	}
	if h > maxH {
		return 0, p.errf("hour %d out of range", h)
	}
	secs := h * 3600
	for _, mul := range []int{60, 1} {
		if !p.eat(':') {
			break
		}
		v, err := p.num()
		if err != nil || v > 59 {
			return 0, p.errf("bad minutes or seconds")
		}
		secs += v * mul
	}
	return sign * secs, nil
}

// offset parses a POSIX offset (seconds west of UTC).
func (p *parser) offset() (int, error) { return p.hms(24) }

func (p *parser) change() (Change, error) {
	var c Change
	var err error
	switch {
	case p.eat('M'):
		c.Kind = 'M'
		if c.M, err = p.num(); err != nil || c.M < 1 || c.M > 12 || !p.eat('.') {
			return c, p.errf("bad month in Mm.w.d")
		}
		if c.W, err = p.num(); err != nil || c.W < 1 || c.W > 5 || !p.eat('.') {
			return c, p.errf("bad week in Mm.w.d")
		}
		if c.D, err = p.num(); err != nil || c.D > 6 {
			return c, p.errf("bad day in Mm.w.d")
		}
	case p.eat('J'):
		c.Kind = 'J'
		if c.N, err = p.num(); err != nil || c.N < 1 || c.N > 365 {
			return c, p.errf("bad Julian day")
		}
	default:
		c.Kind = 'n'
		if c.N, err = p.num(); err != nil || c.N > 365 {
			return c, p.errf("bad day of year")
		}
	}
	c.Secs = 7200
	if p.eat('/') {
		if c.Secs, err = p.hms(167); err != nil {
			return c, err
		}
	}
	return c, nil
}

// Offset returns the UTC offset in seconds east at t.
func (r Rule) Offset(t time.Time) int {
	if !r.HasDst {
		return r.StdOff
	}
	u := t.Unix()
	year := t.UTC().Add(time.Duration(r.StdOff) * time.Second).Year()
	start := r.Start.unix(year) - int64(r.StdOff)
	end := r.End.unix(year) - int64(r.DstOff)
	var dst bool
	if start < end {
		dst = start <= u && u < end
	} else {
		dst = !(end <= u && u < start)
	}
	if dst {
		return r.DstOff
	}
	return r.StdOff
}

// unix returns the local wall time of the change in year, as seconds since
// the epoch counted as if local time were UTC.
func (c Change) unix(year int) int64 {
	var day time.Time
	switch c.Kind {
	case 'M':
		first := time.Date(year, time.Month(c.M), 1, 0, 0, 0, 0, time.UTC)
		d := 1 + (c.D-int(first.Weekday())+7)%7 + (c.W-1)*7
		days := time.Date(year, time.Month(c.M)+1, 0, 0, 0, 0, 0, time.UTC).Day()
		for d > days {
			d -= 7
		}
		day = time.Date(year, time.Month(c.M), d, 0, 0, 0, 0, time.UTC)
	case 'J':
		n := c.N
		if isLeap(year) && n >= 60 {
			n++
		}
		day = time.Date(year, 1, n, 0, 0, 0, 0, time.UTC)
	default:
		day = time.Date(year, 1, 1+c.N, 0, 0, 0, 0, time.UTC)
	}
	return day.Unix() + int64(c.Secs)
}

func isLeap(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }
