package gifcodec

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

func oneFrame() []frame.Frame {
	var f frame.Frame
	f.Set(1, 1, frame.RGB(10, 20, 30))
	return []frame.Frame{f}
}

func TestEncodeFramesRoundTrips(t *testing.T) {
	var a, b frame.Frame
	a.Set(0, 0, frame.RGB(255, 0, 0))
	b.Set(31, 7, frame.RGB(0, 0, 255))
	b.Set(5, 5, sprite.Transparent) // ignored by Set
	data, err := EncodeFrames([]frame.Frame{a, b}, 60, "hello")
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 2 || g.Delay[0] != 6 || g.LoopCount != 0 || g.Config.Width != 32 || g.Config.Height != 8 {
		t.Fatalf("gif = %d frames, delay %d, loop %d, %dx%d", len(g.Image), g.Delay[0], g.LoopCount, g.Config.Width, g.Config.Height)
	}
	if r, _, _, _ := g.Image[0].At(0, 0).RGBA(); r>>8 != 255 {
		t.Error("frame 0 pixel")
	}
	if _, _, bl, _ := g.Image[1].At(31, 7).RGBA(); bl>>8 != 255 {
		t.Error("frame 1 pixel")
	}
	if c, _ := Comments(data); len(c) != 1 || c[0] != "hello" {
		t.Errorf("comments = %q", c)
	}
	if _, err := EncodeFrames(nil, 60); err == nil {
		t.Error("no frames accepted")
	}
}

func TestEncodeRejectsTooManyColours(t *testing.T) {
	frames := make([]frame.Frame, 2)
	for i := range 257 {
		frames[i/256].Set(i%32, (i/32)%8, frame.RGB(uint8(i), uint8(i>>8), 1))
	}
	if _, err := EncodeFrames(frames, 60); err == nil {
		t.Error("257 colours accepted")
	}
}

func TestCommentsSplitsLongCommentIntoSubBlocks(t *testing.T) {
	data, _ := EncodeFrames(oneFrame(), 60)
	long := strings.Repeat("x", 600)
	got, err := Comments(InsertComment(data, long))
	if err != nil || len(got) != 1 || got[0] != long {
		t.Errorf("comments=%d err=%v", len(got), err)
	}
	if _, err := Comments([]byte("PNG")); err == nil {
		t.Error("non-GIF accepted")
	}
}

func TestWithIntroPrependsTextToForeignGIF(t *testing.T) {
	pal := color.Palette{color.Black, color.RGBA{0, 255, 0, 255}}
	f := image.NewPaletted(image.Rect(0, 0, 32, 8), pal)
	f.SetColorIndex(5, 5, 1)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{f, f}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	intro := make([]frame.Frame, 3)
	intro[1].Set(2, 2, frame.White)
	out, err := WithIntro(buf.Bytes(), intro, 60)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3+2 {
		t.Fatalf("%d frames, want 5", len(g.Image))
	}
	if r, gr, _, _ := g.Image[3].At(5, 5).RGBA(); r != 0 || gr == 0 {
		t.Error("original frame changed")
	}
	if r, _, _, _ := g.Image[1].At(2, 2).RGBA(); r>>8 != 255 {
		t.Error("intro frame not drawn")
	}
	if g.Delay[3] != 10 || g.Delay[0] != 6 {
		t.Errorf("delays %d, %d", g.Delay[0], g.Delay[3])
	}
}

func TestWithIntroRejectsWrongSize(t *testing.T) {
	var buf bytes.Buffer
	_ = gif.Encode(&buf, image.NewPaletted(image.Rect(0, 0, 16, 16), color.Palette{color.Black}), nil)
	if _, err := WithIntro(buf.Bytes(), oneFrame(), 60); err == nil {
		t.Error("16x16 GIF accepted")
	}
}

// Replaces TestHeartIcon: the built-in heart.pix encodes as 4 frames of
// 8×8 (the old HeartIcon's assertions).
func TestHeartIcon(t *testing.T) {
	src, err := os.ReadFile("../../../assets/icons/heart.pix")
	if err != nil {
		t.Fatal(err)
	}
	s, err := sprite.ParsePix(src)
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeSprite(s)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 4 {
		t.Fatalf("got %d frames, want 4", len(g.Image))
	}
	for i, img := range g.Image {
		if b := img.Bounds(); b.Dx() != 8 || b.Dy() != 8 {
			t.Errorf("frame %d is %v, want 8x8", i, b)
		}
	}
	if g.Delay[0] != 45 || g.Delay[1] != 12 {
		t.Errorf("delays = %v", g.Delay)
	}
}
