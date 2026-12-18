package sprite

import (
	"fmt"
	"strconv"
	"strings"
)

// Limits of the .pix format.
const (
	MaxSize  = 256
	MinDelay = 10
	MaxDelay = 10000
)

// ParseError is a .pix error with the 1-based line it was found on.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// ParsePix parses the .pix format:
//
//	# comment
//	size 8x8
//	palette r #E60028
//	frame 450ms
//	(height rows of width keys)
//
// '.' is transparent, whether or not the palette names it.
func ParsePix(src []byte) (Sprite, error) {
	var s Sprite
	palette := map[byte]Color{}
	var cur *Image
	row := 0
	fail := func(line int, format string, a ...any) (Sprite, error) {
		return Sprite{}, &ParseError{Line: line, Msg: fmt.Sprintf(format, a...)}
	}
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	last := 0
	for i, raw := range lines {
		n := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		last = n
		// Rows never contain spaces; directives always do.
		if cur != nil && row < s.H && !strings.ContainsAny(line, " \t") {
			if len(line) != s.W {
				return fail(n, "row has %d pixels, want %d", len(line), s.W)
			}
			for x := 0; x < s.W; x++ {
				k := line[x]
				if k == '.' {
					continue
				}
				c, ok := palette[k]
				if !ok {
					return fail(n, "key %q is not in the palette", k)
				}
				cur.Set(x, row, c)
			}
			row++
			continue
		}
		fields := strings.Fields(line)
		switch fields[0] {
		case "size":
			if s.W != 0 {
				return fail(n, "size given twice")
			}
			if len(fields) != 2 {
				return fail(n, "want: size WxH")
			}
			w, h, ok := strings.Cut(fields[1], "x")
			wi, err1 := strconv.Atoi(w)
			hi, err2 := strconv.Atoi(h)
			if !ok || err1 != nil || err2 != nil || wi < 1 || hi < 1 || wi > MaxSize || hi > MaxSize {
				return fail(n, "bad size %q (want WxH, each 1 to %d)", fields[1], MaxSize)
			}
			s.W, s.H = wi, hi
		case "palette":
			if len(fields) != 3 || len(fields[1]) != 1 || fields[1][0] <= ' ' || fields[1][0] > '~' {
				return fail(n, "want: palette KEY #RRGGBB (KEY one printable character)")
			}
			k := fields[1][0]
			if _, dup := palette[k]; dup {
				return fail(n, "palette key %q given twice", k)
			}
			c, err := parseHex(fields[2])
			if err != nil {
				return fail(n, "%v", err)
			}
			palette[k] = c
		case "frame":
			if s.W == 0 {
				return fail(n, "frame before size")
			}
			if len(fields) != 2 || !strings.HasSuffix(fields[1], "ms") {
				return fail(n, "want: frame Nms")
			}
			d, err := strconv.Atoi(strings.TrimSuffix(fields[1], "ms"))
			if err != nil || d < MinDelay || d > MaxDelay {
				return fail(n, "frame delay %q must be %d to %d ms", fields[1], MinDelay, MaxDelay)
			}
			if cur != nil && row < s.H {
				return fail(n, "previous frame has %d rows, want %d", row, s.H)
			}
			s.Frames = append(s.Frames, NewImage(s.W, s.H))
			s.DelaysMs = append(s.DelaysMs, d)
			cur, row = &s.Frames[len(s.Frames)-1], 0
		default:
			if cur != nil {
				return fail(n, "too many rows (frame has %d)", s.H)
			}
			return fail(n, "unknown line %q", fields[0])
		}
	}
	if len(s.Frames) == 0 {
		return fail(max(last, 1), "no frames")
	}
	if row < s.H {
		return fail(last, "last frame has %d rows, want %d", row, s.H)
	}
	return s, nil
}

func parseHex(v string) (Color, error) {
	if len(v) != 7 || v[0] != '#' {
		return Color{}, fmt.Errorf("bad colour %q (want #RRGGBB)", v)
	}
	n, err := strconv.ParseUint(v[1:], 16, 32)
	if err != nil {
		return Color{}, fmt.Errorf("bad colour %q (want #RRGGBB)", v)
	}
	return RGB(uint8(n>>16), uint8(n>>8), uint8(n)), nil
}
