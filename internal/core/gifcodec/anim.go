package gifcodec

import (
	"bytes"
	"errors"
	"image/gif"
)

// Anim is a GIF composited frame by frame, as the clock shows it.
type Anim struct {
	W, H    int
	DelayMs []int
	// Frames hold one 0xRRGGBB value per pixel, row by row.
	Frames [][]uint32
}

// Decode composites every GIF frame over black, honouring disposal, and
// returns the screens (any size; the clock's is 32×8).
func Decode(data []byte) (Anim, error) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return Anim{}, err
	}
	if len(g.Image) == 0 {
		return Anim{}, errors.New("the GIF has no frames")
	}
	w, h := g.Config.Width, g.Config.Height
	screen := make([]uint32, w*h)
	a := Anim{W: w, H: h}
	for i, fr := range g.Image {
		var before []uint32
		if g.Disposal != nil && g.Disposal[i] == gif.DisposalPrevious {
			before = append([]uint32(nil), screen...)
		}
		b := fr.Bounds()
		for y := max(b.Min.Y, 0); y < min(b.Max.Y, h); y++ {
			for x := max(b.Min.X, 0); x < min(b.Max.X, w); x++ {
				r, gg, bb, al := fr.At(x, y).RGBA()
				if al == 0 {
					continue // transparent: keep what is below
				}
				screen[y*w+x] = (r>>8)<<16 | (gg>>8)<<8 | bb>>8
			}
		}
		a.Frames = append(a.Frames, append([]uint32(nil), screen...))
		a.DelayMs = append(a.DelayMs, max(10, g.Delay[i]*10))
		switch {
		case before != nil:
			screen = before
		case g.Disposal != nil && g.Disposal[i] == gif.DisposalBackground:
			for y := max(b.Min.Y, 0); y < min(b.Max.Y, h); y++ {
				for x := max(b.Min.X, 0); x < min(b.Max.X, w); x++ {
					screen[y*w+x] = 0
				}
			}
		}
	}
	return a, nil
}
