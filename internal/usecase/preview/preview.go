// Package preview turns pixie content into frames for the browser
// emulator. Message frames approximate the clock: pixie's Small font
// stands in for the AWTRIX font, and effects and overlays are not drawn.
package preview

import (
	"strconv"
	"strings"

	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

// StepMs is the time per scrolled pixel.
const StepMs = 60

// Note labels message previews.
const Note = "Approximation: pixie's font, not the clock's; effects and overlays are not shown."

// Message is the scrolling text as the emulator plays it. icon may be
// nil. color is "#RRGGBB" or "" (white); rainbow colours each letter.
func Message(text string, icon *sprite.Sprite, color string, rainbow bool) gifcodec.Anim {
	f := font.Small
	var sb strings.Builder
	for _, r := range text {
		if !f.Has(r) {
			if u := []rune(strings.ToUpper(string(r))); len(u) == 1 && f.Has(u[0]) {
				r = u[0]
			} else {
				r = ' '
			}
		}
		sb.WriteRune(r)
	}
	text = sb.String()
	left := 0
	if icon != nil {
		left = 9
	}
	c := parseColor(color)
	width := f.Width(text)
	span := frame.W - left
	a := gifcodec.Anim{W: frame.W, H: frame.H}
	for off := 0; off <= span+width; off++ {
		var fr frame.Frame
		x := left + span - off
		for i, r := range []rune(text) {
			cc := c
			if rainbow {
				cc = hue(i * 40)
			}
			if x+f.Width(string(r)) > left && x < frame.W {
				var tmp frame.Frame
				tmp.Text(f, string(r), x, 1, cc)
				for yy := range frame.H {
					for xx := left; xx < frame.W; xx++ {
						if p := tmp.At(xx, yy); p != (frame.Color{}) {
							fr.Set(xx, yy, p)
						}
					}
				}
			}
			x += f.Width(string(r)) + 1
		}
		if icon != nil {
			fr.Blit(icon.Frames[0], 0, 0)
		}
		a.Frames = append(a.Frames, fr.Bitmap())
		a.DelayMs = append(a.DelayMs, StepMs)
	}
	return a
}

// Sprite plays a sprite (an icon) on the 32×8 screen, centred.
func Sprite(s sprite.Sprite) gifcodec.Anim {
	a := gifcodec.Anim{W: frame.W, H: frame.H}
	for i, sf := range s.Frames {
		var fr frame.Frame
		fr.Blit(sf, (frame.W-sf.W)/2, (frame.H-sf.H)/2)
		a.Frames = append(a.Frames, fr.Bitmap())
		d := 100
		if i < len(s.DelaysMs) {
			d = s.DelaysMs[i]
		}
		a.DelayMs = append(a.DelayMs, max(10, d))
	}
	return a
}

func parseColor(s string) frame.Color {
	s = strings.TrimPrefix(s, "#")
	if v, err := strconv.ParseUint(s, 16, 32); err == nil && len(s) == 6 {
		return frame.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
	}
	return frame.RGB(255, 255, 255)
}

// hue is a full-saturation colour at deg degrees.
func hue(deg int) frame.Color {
	deg %= 360
	x := uint8(255 * (60 - abs(deg%120-60)) / 60)
	switch deg / 60 {
	case 0:
		return frame.RGB(255, x, 0)
	case 1:
		return frame.RGB(x, 255, 0)
	case 2:
		return frame.RGB(0, 255, x)
	case 3:
		return frame.RGB(0, x, 255)
	case 4:
		return frame.RGB(x, 0, 255)
	}
	return frame.RGB(255, 0, x)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
