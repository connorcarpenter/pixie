// Package frame is the 32×8 screen buffer and integer drawing on it.
package frame

import (
	"strings"

	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

// Screen size of the TC001.
const (
	W = 32
	H = 8
)

// Color is sprite.Color, re-exported for drawing code.
type Color = sprite.Color

// Common colours.
var (
	Black = sprite.RGB(0, 0, 0)
	White = sprite.RGB(255, 255, 255)
)

// RGB returns an opaque colour.
func RGB(r, g, b uint8) Color { return sprite.RGB(r, g, b) }

// Frame is one screenful. The zero value is black. Frames are values:
// assignment copies the pixels.
type Frame struct {
	pix [W * H]Color
}

// At returns the colour at (x, y), or black outside the screen.
func (f *Frame) At(x, y int) Color {
	if x < 0 || y < 0 || x >= W || y >= H {
		return Black
	}
	return f.pix[y*W+x]
}

// Set sets (x, y). Outside the screen, or with a transparent colour, it
// does nothing.
func (f *Frame) Set(x, y int, c Color) {
	if x < 0 || y < 0 || x >= W || y >= H || c.Invisible {
		return
	}
	f.pix[y*W+x] = c
}

// Clear fills the whole screen.
func (f *Frame) Clear(c Color) { f.Fill(0, 0, W, H, c) }

// Fill fills the w×h rectangle at (x, y).
func (f *Frame) Fill(x, y, w, h int, c Color) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			f.Set(i, j, c)
		}
	}
}

// Rect draws the outline of the w×h rectangle at (x, y).
func (f *Frame) Rect(x, y, w, h int, c Color) {
	if w <= 0 || h <= 0 {
		return
	}
	f.Line(x, y, x+w-1, y, c)
	f.Line(x, y+h-1, x+w-1, y+h-1, c)
	f.Line(x, y, x, y+h-1, c)
	f.Line(x+w-1, y, x+w-1, y+h-1, c)
}

// Line draws a line from (x0, y0) to (x1, y1), both ends included
// (Bresenham).
func (f *Frame) Line(x0, y0, x1, y1 int, c Color) {
	dx, sx := abs(x1-x0), sign(x1-x0)
	dy, sy := -abs(y1-y0), sign(y1-y0)
	e := dx + dy
	for {
		f.Set(x0, y0, c)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * e
		if e2 >= dy {
			e += dy
			x0 += sx
		}
		if e2 <= dx {
			e += dx
			y0 += sy
		}
	}
}

// Blit draws img with its top-left corner at (x, y), skipping transparent
// pixels.
func (f *Frame) Blit(img sprite.Image, x, y int) {
	for j := 0; j < img.H; j++ {
		for i := 0; i < img.W; i++ {
			f.Set(x+i, y+j, img.At(i, j))
		}
	}
}

// Text draws s with fnt, its top-left corner at (x, y), one pixel between
// glyphs. Runes without a glyph are skipped. It returns the x just past the
// last glyph's gap, so calls can be chained.
func (f *Frame) Text(fnt *font.Font, s string, x, y int, c Color) int {
	for _, r := range s {
		rows, ok := fnt.Glyph(r)
		if !ok {
			continue
		}
		for j, row := range rows {
			for i := 0; i < len(row); i++ {
				if row[i] == '#' {
					f.Set(x+i, y+j, c)
				}
			}
		}
		x += len(rows[0]) + 1
	}
	return x
}

// Equal reports whether two frames have the same pixels.
func (f *Frame) Equal(g *Frame) bool { return f.pix == g.pix }

// Bitmap returns the pixels as 0xRRGGBB, row-major, as AWTRIX's draw
// commands take them.
func (f *Frame) Bitmap() []uint32 {
	out := make([]uint32, W*H)
	for i, c := range f.pix {
		out[i] = c.RGB24()
	}
	return out
}

// Art renders the frame as text, one line per row: '.' for black, and for
// other colours the key from keys (or '#' if the colour has none). For tests
// and debugging.
func (f *Frame) Art(keys map[Color]byte) string {
	var b strings.Builder
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			c := f.At(x, y)
			switch k, ok := keys[c]; {
			case ok:
				b.WriteByte(k)
			case c == Black:
				b.WriteByte('.')
			default:
				b.WriteByte('#')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}
