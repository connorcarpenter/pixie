package awtrix

import (
	"encoding/json"
	"fmt"
)

// Color is a 24-bit RGB color, 0xRRGGBB.
type Color uint32

// Hex returns the color as #RRGGBB.
func (c Color) Hex() string { return fmt.Sprintf("#%06X", uint32(c)&0xFFFFFF) }

// DrawCmd is one drawing command of a draw array (F2). The set is closed:
// Pixel, Line, Rect, FillRect, Circle, FillCircle, Text, Bitmap.
type DrawCmd interface {
	json.Marshaler
	drawCmd()
}

// Pixel is dp: one pixel.
type Pixel struct {
	X, Y int
	C    Color
}

// Line is dl: a line between two points.
type Line struct {
	X0, Y0, X1, Y1 int
	C              Color
}

// Rect is dr: a rectangle outline.
type Rect struct {
	X, Y, W, H int
	C          Color
}

// FillRect is df: a filled rectangle.
type FillRect struct {
	X, Y, W, H int
	C          Color
}

// Circle is dc: a circle outline.
type Circle struct {
	X, Y, R int
	C       Color
}

// FillCircle is dfc: a filled circle.
type FillCircle struct {
	X, Y, R int
	C       Color
}

// Text is dt: text in the clock's font.
type Text struct {
	X, Y int
	S    string
	C    Color
}

// Bitmap is db: a W×H block of 24-bit colors, row by row.
type Bitmap struct {
	X, Y, W, H int
	Pix        []uint32
}

func (Pixel) drawCmd()      {}
func (Line) drawCmd()       {}
func (Rect) drawCmd()       {}
func (FillRect) drawCmd()   {}
func (Circle) drawCmd()     {}
func (FillCircle) drawCmd() {}
func (Text) drawCmd()       {}
func (Bitmap) drawCmd()     {}

func cmd(name string, args ...any) ([]byte, error) {
	return json.Marshal(map[string][]any{name: args})
}

// MarshalJSON writes {"dp":[x,y,"#RRGGBB"]}.
func (p Pixel) MarshalJSON() ([]byte, error) { return cmd("dp", p.X, p.Y, p.C.Hex()) }

// MarshalJSON writes {"dl":[x0,y0,x1,y1,"#RRGGBB"]}.
func (l Line) MarshalJSON() ([]byte, error) { return cmd("dl", l.X0, l.Y0, l.X1, l.Y1, l.C.Hex()) }

// MarshalJSON writes {"dr":[x,y,w,h,"#RRGGBB"]}.
func (r Rect) MarshalJSON() ([]byte, error) { return cmd("dr", r.X, r.Y, r.W, r.H, r.C.Hex()) }

// MarshalJSON writes {"df":[x,y,w,h,"#RRGGBB"]}.
func (r FillRect) MarshalJSON() ([]byte, error) { return cmd("df", r.X, r.Y, r.W, r.H, r.C.Hex()) }

// MarshalJSON writes {"dc":[x,y,r,"#RRGGBB"]}.
func (c Circle) MarshalJSON() ([]byte, error) { return cmd("dc", c.X, c.Y, c.R, c.C.Hex()) }

// MarshalJSON writes {"dfc":[x,y,r,"#RRGGBB"]}.
func (c FillCircle) MarshalJSON() ([]byte, error) { return cmd("dfc", c.X, c.Y, c.R, c.C.Hex()) }

// MarshalJSON writes {"dt":[x,y,"text","#RRGGBB"]}.
func (t Text) MarshalJSON() ([]byte, error) { return cmd("dt", t.X, t.Y, t.S, t.C.Hex()) }

// MarshalJSON writes {"db":[x,y,w,h,[c,...]]}. It fails when the pixel
// count is not W×H.
func (b Bitmap) MarshalJSON() ([]byte, error) {
	if b.W <= 0 || b.H <= 0 || len(b.Pix) != b.W*b.H {
		return nil, fmt.Errorf("bitmap %dx%d with %d pixels", b.W, b.H, len(b.Pix))
	}
	pix := b.Pix
	if pix == nil {
		pix = []uint32{}
	}
	return cmd("db", b.X, b.Y, b.W, b.H, pix)
}
