package sprite

import (
	"errors"
	"strings"
	"testing"
)

const heart = `# heart
size 3x2
palette . #000000
palette r #E60028
frame 450ms
r.r
.r.
frame 120ms
...
rrr
`

func TestParsePix(t *testing.T) {
	s, err := ParsePix([]byte(heart))
	if err != nil {
		t.Fatal(err)
	}
	if s.W != 3 || s.H != 2 || len(s.Frames) != 2 || s.DelaysMs[0] != 450 || s.DelaysMs[1] != 120 {
		t.Fatalf("sprite = %+v", s)
	}
	red := RGB(0xE6, 0, 0x28)
	f := s.Frames[0]
	if f.At(0, 0) != red || f.At(1, 0) != Transparent || f.At(1, 1) != red || f.At(9, 9) != Transparent {
		t.Errorf("frame 0 = %v", f.Pix)
	}
	if s.Frames[1].At(0, 0) != Transparent || s.Frames[1].At(2, 1) != red {
		t.Errorf("frame 1 = %v", s.Frames[1].Pix)
	}
}

func TestParsePixErrors(t *testing.T) {
	cases := []struct{ src, want string }{
		{"size 2x1\nframe 100ms\nrr\n", "line 3: key 'r' is not in the palette"},
		{"size 2x1\nframe 100ms\n.\n", "line 3: row has 1 pixels, want 2"},
		{"size 2x2\nframe 100ms\n..\n", "line 3: last frame has 1 rows, want 2"},
		{"size 2x1\nframe 100ms\n..\n..\n", "line 4: too many rows (frame has 1)"},
		{"size 2x1\n", "line 1: no frames"},
		{"frame 100ms\n", "line 1: frame before size"},
		{"size 2x1\nframe 5ms\n..\n", "line 2: frame delay \"5ms\" must be 10 to 10000 ms"},
		{"size 0x1\n", "line 1: bad size \"0x1\" (want WxH, each 1 to 256)"},
		{"size 1x1\npalette r #E60028\npalette r #000000\n", "line 3: palette key 'r' given twice"},
		{"size 1x1\npalette r red\n", "line 2: bad colour \"red\" (want #RRGGBB)"},
		{"size 1x1\npalette rr #000000\n", "line 2: want: palette KEY #RRGGBB (KEY one printable character)"},
		{"bogus\n", "line 1: unknown line \"bogus\""},
		{"size 2x2\nframe 100ms\n..\nframe 100ms\n", "line 4: previous frame has 1 rows, want 2"},
	}
	for _, c := range cases {
		_, err := ParsePix([]byte(c.src))
		var pe *ParseError
		if !errors.As(err, &pe) || err.Error() != c.want {
			t.Errorf("%q: err = %v, want %s", strings.ReplaceAll(c.src, "\n", `\n`), err, c.want)
		}
	}
}

func TestColor(t *testing.T) {
	if RGB(1, 2, 3).Hex() != "#010203" || RGB(1, 2, 3).RGB24() != 0x010203 || Transparent.RGB24() != 0 {
		t.Error("colour helpers")
	}
}
