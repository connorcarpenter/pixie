package scene

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
)

// heartPalette holds the colors of the heart icon: background, red, pink and
// a white highlight.
var heartPalette = color.Palette{
	color.RGBA{0, 0, 0, 255},
	color.RGBA{230, 0, 40, 255},
	color.RGBA{255, 90, 150, 255},
	color.RGBA{255, 220, 235, 255},
}

// heartFrames are the 8×8 frames of the beating heart. '.' is background,
// 'r' red, 'p' pink and 'w' the highlight.
var heartFrames = []struct {
	rows  [8]string
	delay int // in 1/100 s
}{
	{[8]string{
		"........",
		".rr.rr..",
		"rwprrrr.",
		"rprrrrr.",
		".rrrrr..",
		"..rrr...",
		"...r....",
		"........",
	}, 45},
	{[8]string{
		"........",
		"........",
		"..p.p...",
		".ppppp..",
		"..ppp...",
		"...p....",
		"........",
		"........",
	}, 12},
	{[8]string{
		"........",
		".rr.rr..",
		"rwprrrr.",
		"rprrrrr.",
		".rrrrr..",
		"..rrr...",
		"...r....",
		"........",
	}, 15},
	{[8]string{
		"........",
		"........",
		"..p.p...",
		".ppppp..",
		"..ppp...",
		"...p....",
		"........",
		"........",
	}, 12},
}

// HeartIcon returns an 8×8 animated GIF of a beating heart, sized for an
// AWTRIX 3 app icon.
func HeartIcon() ([]byte, error) {
	g := &gif.GIF{}
	for _, f := range heartFrames {
		img := image.NewPaletted(image.Rect(0, 0, 8, 8), heartPalette)
		for y, row := range f.rows {
			for x, c := range row {
				switch c {
				case 'r':
					img.SetColorIndex(x, y, 1)
				case 'p':
					img.SetColorIndex(x, y, 2)
				case 'w':
					img.SetColorIndex(x, y, 3)
				}
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, f.delay)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
