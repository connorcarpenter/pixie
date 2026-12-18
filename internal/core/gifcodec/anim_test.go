package gifcodec

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func twoFrameGIF(t *testing.T, disposal byte) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.RGBA{255, 0, 16, 255}}
	a := image.NewPaletted(image.Rect(0, 0, 32, 8), pal)
	a.SetColorIndex(0, 0, 1)
	b := image.NewPaletted(image.Rect(1, 0, 2, 1), pal)
	b.SetColorIndex(1, 0, 1)
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, &gif.GIF{
		Image: []*image.Paletted{a, b}, Delay: []int{6, 8},
		Disposal: []byte{disposal, gif.DisposalNone},
		Config:   image.Config{ColorModel: pal, Width: 32, Height: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodeCompositesPartialFrames(t *testing.T) {
	a, err := Decode(twoFrameGIF(t, gif.DisposalNone))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Frames) != 2 || len(a.Frames[0]) != 32*8 {
		t.Fatalf("frames %d, len %d", len(a.Frames), len(a.Frames[0]))
	}
	if f := a.Frames[1]; f[0] != 0xff0010 || f[1] != 0xff0010 || f[2] != 0 {
		t.Errorf("frame 2 starts %06x %06x %06x, want both pixels lit", f[0], f[1], f[2])
	}
	if a.DelayMs[0] != 60 || a.DelayMs[1] != 80 {
		t.Errorf("delays %v", a.DelayMs)
	}
}

func TestDecodeHonorsBackgroundDisposal(t *testing.T) {
	a, err := Decode(twoFrameGIF(t, gif.DisposalBackground))
	if err != nil {
		t.Fatal(err)
	}
	if f := a.Frames[1]; f[0] != 0 || f[1] != 0xff0010 {
		t.Errorf("frame 2 starts %06x %06x, want first pixel cleared", f[0], f[1])
	}
}

func TestDecodeRejectsNonGIF(t *testing.T) {
	if _, err := Decode([]byte("nope")); err == nil {
		t.Error("non-GIF accepted")
	}
}
