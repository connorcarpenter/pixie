package colorx

import (
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

func TestHue(t *testing.T) {
	cases := map[int]sprite.Color{0: sprite.RGB(255, 0, 0), 16: sprite.RGB(127, 255, 0), 32: sprite.RGB(0, 255, 255), 48: sprite.RGB(127, 0, 255)}
	for i, want := range cases {
		if got := Hue(i, 64); got != want {
			t.Errorf("Hue(%d) = %v, want %v", i, got, want)
		}
	}
}

func TestScale(t *testing.T) {
	if got := Scale(sprite.RGB(200, 100, 10), 0.5); got != sprite.RGB(100, 50, 5) {
		t.Errorf("Scale = %v", got)
	}
	if Scale(sprite.Transparent, 0.5) != sprite.Transparent {
		t.Error("transparent changed")
	}
}
