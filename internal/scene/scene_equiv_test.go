package scene

import (
	"testing"

	"github.com/connorcarpenter/pixie"
	cscene "github.com/connorcarpenter/pixie/internal/core/scene"
)

// TestCoreSceneMatchesWithoutSnow proves core/scene draws the same text and
// figures as this package: with snow off, every frame of every built-in
// scene is pixel-identical. Temporary: deleted with this package (step 4.5).
func TestCoreSceneMatchesWithoutSnow(t *testing.T) {
	art, err := pixie.SceneArt()
	if err != nil {
		t.Fatal(err)
	}
	for file, old := range Scenes() {
		nw := cscene.Scenes()[file]
		old.Snow, nw.Snow = 0, 0
		old.Name, nw.Name = "Katie", "Katie"
		a, err := old.Frames()
		if err != nil {
			t.Fatal(err)
		}
		b, err := nw.Frames(art)
		if err != nil {
			t.Fatal(err)
		}
		if len(a) != len(b) {
			t.Fatalf("%s: %d vs %d frames", file, len(a), len(b))
		}
		for k := range a {
			for y := 0; y < Height; y++ {
				for x := 0; x < Width; x++ {
					r, g, bl, _ := a[k].At(x, y).RGBA()
					c := b[k].At(x, y)
					if uint8(r>>8) != c.R || uint8(g>>8) != c.G || uint8(bl>>8) != c.B {
						t.Fatalf("%s frame %d (%d,%d): old %v, new %v", file, k, x, y, a[k].At(x, y), c)
					}
				}
			}
		}
	}
}
