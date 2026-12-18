package rtttl

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	s, err := Parse("Simpsons:d=4,o=5,b=160:c.6,e6,f#6,8a6,g.6,p,8a#,2b")
	if err != nil {
		t.Fatal(err)
	}
	// Quarter at 160 bpm = 375 ms; dotted = 562; eighth = 187; half = 750.
	want := []Note{
		{0, 6, 562}, {4, 6, 375}, {6, 6, 375}, {9, 6, 187},
		{7, 6, 562}, {-1, 5, 375}, {10, 5, 187}, {11, 5, 750},
	}
	if len(s.Notes) != len(want) {
		t.Fatalf("notes = %v", s.Notes)
	}
	for i, n := range want {
		if s.Notes[i] != n {
			t.Errorf("note %d = %+v, want %+v", i, s.Notes[i], n)
		}
	}
	if s.Name != "Simpsons" || s.BPM != 160 || s.DurationMs() != 562+375+375+187+562+375+187+750 {
		t.Errorf("song = %+v, %d ms", s, s.DurationMs())
	}
}

func TestDefaults(t *testing.T) {
	s, err := Parse("x::c,8e.,b#")
	if err != nil {
		t.Fatal(err)
	}
	// d=4, o=6, b=63: quarter = 952 ms; dotted eighth = 714 ms.
	if s.BPM != 63 || s.Notes[0] != (Note{0, 6, 952}) || s.Notes[1] != (Note{4, 6, 714}) || s.Notes[2] != (Note{0, 7, 952}) {
		t.Errorf("song = %+v", s)
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{
		"nocolons", "x:b=10:c", "x:b=1000:c", "x:o=9:c", "x:d=3:c", "x:q=1:c",
		"x:d=4:", "x:d=4:z", "x:d=4:3c", "x:d=4:c9", "x:d=4:c#x",
		"x::" + strings.Repeat("c,", MaxLen),
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("%.30q parsed", src)
		}
	}
}
