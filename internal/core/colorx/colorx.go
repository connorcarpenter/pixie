// Package colorx is colour math that needs floats (not lockstep-safe; apps
// cannot import it).
package colorx

import "github.com/connorcarpenter/pixie/internal/core/sprite"

// Hue returns the fully saturated rainbow colour for hue step i of steps
// (0 is red). It matches the colours of pixie's original scenes exactly.
func Hue(i, steps int) sprite.Color {
	h := float64(i) / float64(steps) * 6
	sector := int(h)
	f := h - float64(sector)
	q, t := 1-f, f
	var r, g, b float64
	switch sector % 6 {
	case 0:
		r, g, b = 1, t, 0
	case 1:
		r, g, b = q, 1, 0
	case 2:
		r, g, b = 0, 1, t
	case 3:
		r, g, b = 0, q, 1
	case 4:
		r, g, b = t, 0, 1
	default:
		r, g, b = 1, 0, q
	}
	return sprite.RGB(uint8(r*255), uint8(g*255), uint8(b*255))
}

// Scale returns c with each channel multiplied by k (0..1), e.g. to dim.
func Scale(c sprite.Color, k float64) sprite.Color {
	if c.Invisible {
		return c
	}
	k = min(max(k, 0), 1)
	return sprite.RGB(uint8(float64(c.R)*k), uint8(float64(c.G)*k), uint8(float64(c.B)*k))
}
