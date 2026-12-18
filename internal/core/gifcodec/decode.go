package gifcodec

import (
	"bytes"
	"errors"
	"image/gif"

	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

// DecodeSprite composites every frame of a GIF over black, as the clock
// shows it, and returns the frames as a sprite.
func DecodeSprite(data []byte) (sprite.Sprite, error) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return sprite.Sprite{}, err
	}
	if len(g.Image) == 0 {
		return sprite.Sprite{}, errors.New("the GIF has no frames")
	}
	w, h := g.Config.Width, g.Config.Height
	black := sprite.RGB(0, 0, 0)
	screen := sprite.NewImage(w, h)
	for i := range screen.Pix {
		screen.Pix[i] = black
	}
	s := sprite.Sprite{W: w, H: h}
	for i, fr := range g.Image {
		var before []sprite.Color
		disposal := byte(0)
		if g.Disposal != nil {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			before = append(before, screen.Pix...)
		}
		b := fr.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, gr, bl, a := fr.At(x, y).RGBA()
				if a < 0x8000 {
					continue
				}
				screen.Set(x, y, sprite.RGB(uint8(r>>8), uint8(gr>>8), uint8(bl>>8)))
			}
		}
		out := sprite.NewImage(w, h)
		copy(out.Pix, screen.Pix)
		s.Frames = append(s.Frames, out)
		s.DelaysMs = append(s.DelaysMs, max(10, g.Delay[i]*10))
		switch {
		case before != nil:
			copy(screen.Pix, before)
		case disposal == gif.DisposalBackground:
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					screen.Set(x, y, black)
				}
			}
		}
	}
	return s, nil
}
