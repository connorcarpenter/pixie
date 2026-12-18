// Package sprite holds integer colours, images and animated sprites, and
// parses the .pix text format (spec §5.6).
package sprite

import "fmt"

// Color is an RGB colour. A Color with Invisible set is transparent: Blit
// skips it and encoders draw it black.
type Color struct {
	R, G, B   uint8
	Invisible bool
}

// Transparent is the transparent colour.
var Transparent = Color{Invisible: true}

// RGB returns an opaque colour.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }

// Hex returns the colour as #RRGGBB, or "transparent".
func (c Color) Hex() string {
	if c.Invisible {
		return "transparent"
	}
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// RGB24 returns 0xRRGGBB; transparent is black.
func (c Color) RGB24() uint32 {
	if c.Invisible {
		return 0
	}
	return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// Image is a W×H grid of colours, row-major.
type Image struct {
	W, H int
	Pix  []Color
}

// NewImage returns a transparent image.
func NewImage(w, h int) Image {
	img := Image{W: w, H: h, Pix: make([]Color, w*h)}
	for i := range img.Pix {
		img.Pix[i] = Transparent
	}
	return img
}

// At returns the colour at (x, y), or Transparent outside the image.
func (m Image) At(x, y int) Color {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return Transparent
	}
	return m.Pix[y*m.W+x]
}

// Set sets (x, y); outside the image it does nothing.
func (m Image) Set(x, y int, c Color) {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return
	}
	m.Pix[y*m.W+x] = c
}

// Sprite is an animation: frames of the same size, each with a delay.
type Sprite struct {
	W, H     int
	Frames   []Image
	DelaysMs []int
}
