package gifcodec

import (
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

func TestDecodeSpriteRoundTrips(t *testing.T) {
	src := []byte("size 2x1\npalette . #000000\npalette r #FF0000\nframe 200ms\nr.\nframe 50ms\n.r\n")
	s, err := sprite.ParsePix(src)
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeSprite(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeSprite(data)
	if err != nil {
		t.Fatal(err)
	}
	red, black := sprite.RGB(255, 0, 0), sprite.RGB(0, 0, 0)
	if got.W != 2 || got.H != 1 || len(got.Frames) != 2 {
		t.Fatalf("got %dx%d with %d frames", got.W, got.H, len(got.Frames))
	}
	if got.Frames[0].At(0, 0) != red || got.Frames[0].At(1, 0) != black || got.Frames[1].At(1, 0) != red {
		t.Errorf("pixels = %v %v", got.Frames[0].Pix, got.Frames[1].Pix)
	}
	if got.DelaysMs[0] != 200 || got.DelaysMs[1] != 50 {
		t.Errorf("delays = %v", got.DelaysMs)
	}
	if _, err := DecodeSprite([]byte("nope")); err == nil {
		t.Error("garbage decoded")
	}
}
