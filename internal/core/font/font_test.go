package font

import "testing"

func TestFonts(t *testing.T) {
	for _, f := range []*Font{Big, Small} {
		for r, art := range f.art {
			rows, ok := f.Glyph(r)
			if !ok || len(rows) != f.Height {
				t.Errorf("height %d glyph %q has %d rows (%q)", f.Height, r, len(rows), art)
			}
			for _, row := range rows {
				if len(row) != len(rows[0]) {
					t.Errorf("glyph %q is ragged", r)
				}
			}
		}
		if len(f.art) != len(Big.art) {
			t.Errorf("fonts have different character sets")
		}
	}
	if !Big.Has('a') || Big.Has('é') || Big.Has('ß') {
		t.Error("Has")
	}
	if w := Big.Width("HI"); w != 5+1+3 {
		t.Errorf("Width(HI) = %d", w)
	}
}
