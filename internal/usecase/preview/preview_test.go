package preview

import (
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

func TestMessageScrollsThrough(t *testing.T) {
	a := Message("HI", nil, "#FF0000", false)
	w := font.Small.Width("HI")
	if len(a.Frames) != frame.W+w+1 {
		t.Fatalf("%d frames", len(a.Frames))
	}
	lit := func(px []uint32) int {
		n := 0
		for _, p := range px {
			if p != 0 {
				if p != 0xff0000 {
					t.Fatalf("colour %06x", p)
				}
				n++
			}
		}
		return n
	}
	if lit(a.Frames[0]) != 0 || lit(a.Frames[len(a.Frames)-1]) != 0 || lit(a.Frames[frame.W/2]) == 0 {
		t.Error("text does not scroll in and out")
	}
}

func TestMessageIconStaysAndClipsText(t *testing.T) {
	icon := sprite.Sprite{W: 1, H: 1, Frames: []sprite.Image{{W: 1, H: 1, Pix: []sprite.Color{sprite.RGB(0, 0, 255)}}}, DelaysMs: []int{100}}
	a := Message("WWWWWWWW", &icon, "", true)
	for i, f := range a.Frames {
		if f[0] != 0x0000ff {
			t.Fatalf("frame %d: icon missing", i)
		}
		for y := range frame.H {
			for x := 1; x < 9; x++ {
				if f[y*frame.W+x] != 0 {
					t.Fatalf("frame %d: text at (%d,%d) under the icon gap", i, x, y)
				}
			}
		}
	}
}

func TestSpriteCentred(t *testing.T) {
	img := sprite.NewImage(8, 8)
	img.Set(0, 0, sprite.RGB(1, 2, 3))
	a := Sprite(sprite.Sprite{W: 8, H: 8, Frames: []sprite.Image{img}, DelaysMs: []int{0}})
	if a.Frames[0][12] != 0x010203 || a.DelayMs[0] != 10 {
		t.Errorf("%06x %v", a.Frames[0][12], a.DelayMs)
	}
}
