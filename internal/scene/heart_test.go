package scene

import (
	"bytes"
	"image/gif"
	"testing"
)

func TestHeartIcon(t *testing.T) {
	data, err := HeartIcon()
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != len(heartFrames) {
		t.Fatalf("got %d frames, want %d", len(g.Image), len(heartFrames))
	}
	for i, img := range g.Image {
		if b := img.Bounds(); b.Dx() != 8 || b.Dy() != 8 {
			t.Errorf("frame %d is %v, want 8x8", i, b)
		}
	}
}
