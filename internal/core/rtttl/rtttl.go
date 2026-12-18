// Package rtttl parses and validates RTTTL ringtones (the format AWTRIX
// plays on its buzzer) with integer math only, so it is lockstep-safe.
package rtttl

import (
	"fmt"
	"strconv"
	"strings"
)

// Bounds accepted for the defaults section.
const (
	MinBPM    = 25
	MaxBPM    = 900
	MinOctave = 3
	MaxOctave = 8
	MaxLen    = 1024 // characters; longer songs are refused
)

var durations = []int{1, 2, 4, 8, 16, 32}

// Note is one note. Pitch is the semitone in the octave (0 = C .. 11 = B),
// or -1 for a pause.
type Note struct {
	Pitch  int
	Octave int
	Ms     int
}

// Song is a parsed ringtone.
type Song struct {
	Name  string
	BPM   int
	Notes []Note
}

// DurationMs is the length of the whole song.
func (s Song) DurationMs() int {
	t := 0
	for _, n := range s.Notes {
		t += n.Ms
	}
	return t
}

var pitches = map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11, 'h': 11}

// Parse parses "name:d=4,o=5,b=63:4c,8d#6.,p". Missing defaults are
// d=4, o=6, b=63, as in the RTTTL specification.
func Parse(src string) (Song, error) {
	if len(src) > MaxLen {
		return Song{}, fmt.Errorf("rtttl: longer than %d characters", MaxLen)
	}
	parts := strings.Split(src, ":")
	if len(parts) != 3 {
		return Song{}, fmt.Errorf("rtttl: want name:defaults:notes")
	}
	s := Song{Name: strings.TrimSpace(parts[0]), BPM: 63}
	defDur, defOct := 4, 6
	if d := strings.TrimSpace(parts[1]); d != "" {
		for _, kv := range strings.Split(d, ",") {
			k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if !ok || err != nil {
				return Song{}, fmt.Errorf("rtttl: bad default %q", kv)
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "d":
				if !validDur(n) {
					return Song{}, fmt.Errorf("rtttl: bad default duration %d", n)
				}
				defDur = n
			case "o":
				if n < MinOctave || n > MaxOctave {
					return Song{}, fmt.Errorf("rtttl: default octave %d outside %d..%d", n, MinOctave, MaxOctave)
				}
				defOct = n
			case "b":
				if n < MinBPM || n > MaxBPM {
					return Song{}, fmt.Errorf("rtttl: bpm %d outside %d..%d", n, MinBPM, MaxBPM)
				}
				s.BPM = n
			default:
				return Song{}, fmt.Errorf("rtttl: unknown default %q", k)
			}
		}
	}
	for _, tok := range strings.Split(parts[2], ",") {
		tok = strings.ToLower(strings.TrimSpace(tok))
		if tok == "" {
			continue
		}
		n, err := parseNote(tok, defDur, defOct, s.BPM)
		if err != nil {
			return Song{}, err
		}
		s.Notes = append(s.Notes, n)
	}
	if len(s.Notes) == 0 {
		return Song{}, fmt.Errorf("rtttl: no notes")
	}
	return s, nil
}

func validDur(n int) bool {
	for _, d := range durations {
		if d == n {
			return true
		}
	}
	return false
}

func parseNote(tok string, defDur, defOct, bpm int) (Note, error) {
	bad := func() (Note, error) { return Note{}, fmt.Errorf("rtttl: bad note %q", tok) }
	i := 0
	num := func() (int, bool) {
		j := i
		for i < len(tok) && tok[i] >= '0' && tok[i] <= '9' {
			i++
		}
		if j == i {
			return 0, false
		}
		n, err := strconv.Atoi(tok[j:i])
		return n, err == nil
	}
	dur := defDur
	if n, ok := num(); ok {
		if !validDur(n) {
			return bad()
		}
		dur = n
	}
	if i >= len(tok) {
		return bad()
	}
	note := Note{Pitch: -1, Octave: defOct}
	if tok[i] == 'p' {
		i++
	} else {
		p, ok := pitches[tok[i]]
		if !ok {
			return bad()
		}
		i++
		if i < len(tok) && tok[i] == '#' {
			p++
			i++
		}
		note.Pitch = p % 12
		if p == 12 { // b# is the next octave's c
			note.Octave++
		}
	}
	dotted := false
	if i < len(tok) && tok[i] == '.' {
		dotted = true
		i++
	}
	if n, ok := num(); ok {
		if n < MinOctave || n > MaxOctave {
			return bad()
		}
		if note.Pitch >= 0 {
			note.Octave = n
		}
	}
	if i < len(tok) && tok[i] == '.' {
		dotted = true
		i++
	}
	if i != len(tok) {
		return bad()
	}
	// A whole note lasts 4 beats: 240000 ms / bpm.
	k := 2
	if dotted {
		k = 3
	}
	note.Ms = 240000 * k / (bpm * dur * 2)
	return note, nil
}
