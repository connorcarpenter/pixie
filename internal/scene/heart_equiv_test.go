package scene

import (
	"bytes"
	"image/gif"
	"testing"

	"github.com/connorcarpenter/pixie"
)

// TestHeartPixMatchesHeartIcon proves assets/icons/heart.pix, encoded by
// gifcodec, shows the same pixels and delays as HeartIcon. Temporary: it is
// deleted with this package (plan step 4.5).
func TestHeartPixMatchesHeartIcon(t *testing.T) {
	oldData, err := HeartIcon()
	if err != nil {
		t.Fatal(err)
	}
	newData, err := pixie.HeartIcon()
	if err != nil {
		t.Fatal(err)
	}
	a, err := gif.DecodeAll(bytes.NewReader(oldData))
	if err != nil {
		t.Fatal(err)
	}
	b, err := gif.DecodeAll(bytes.NewReader(newData))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Image) != len(b.Image) {
		t.Fatalf("frames: old %d, new %d", len(a.Image), len(b.Image))
	}
	for i := range a.Image {
		if a.Delay[i] != b.Delay[i] {
			t.Errorf("frame %d delay: old %d, new %d", i, a.Delay[i], b.Delay[i])
		}
		if a.Image[i].Bounds() != b.Image[i].Bounds() {
			t.Fatalf("frame %d bounds differ", i)
		}
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				r1, g1, b1, _ := a.Image[i].At(x, y).RGBA()
				r2, g2, b2, _ := b.Image[i].At(x, y).RGBA()
				if r1 != r2 || g1 != g2 || b1 != b2 {
					t.Errorf("frame %d (%d,%d): old %v, new %v", i, x, y, a.Image[i].At(x, y), b.Image[i].At(x, y))
				}
			}
		}
	}
	if a.LoopCount != b.LoopCount {
		t.Errorf("loop count: old %d, new %d", a.LoopCount, b.LoopCount)
	}
}
