package frame

import (
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

func art(rows ...string) string {
	for i, r := range rows {
		rows[i] = r + strings.Repeat(".", W-len(r))
	}
	for len(rows) < H {
		rows = append(rows, strings.Repeat(".", W))
	}
	return strings.Join(rows, "\n") + "\n"
}

func check(t *testing.T, f *Frame, want string) {
	t.Helper()
	if got := f.Art(nil); got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

func TestLineRectFill(t *testing.T) {
	var f Frame
	f.Line(0, 0, 4, 2, White)
	check(t, &f, art("#", ".##", "...##"))

	f = Frame{}
	f.Rect(1, 1, 4, 3, White)
	f.Fill(10, 0, 2, 2, White)
	check(t, &f, art("..........##", ".####.....##", ".#..#", ".####"))

	f = Frame{}
	f.Line(31, 7, 28, 7, White)
	f.Set(-1, 0, White)
	f.Set(32, 0, White)
	f.Rect(0, 0, 0, 5, White)
	check(t, &f, art("", "", "", "", "", "", "", "............................####"))
}

func TestBlitSkipsTransparentAndClips(t *testing.T) {
	img := sprite.NewImage(3, 2)
	img.Set(0, 0, White)
	img.Set(2, 1, White)
	var f Frame
	f.Clear(RGB(1, 1, 1))
	f.Blit(img, 30, 6)
	keys := map[Color]byte{RGB(1, 1, 1): 'o'}
	want := strings.Repeat(strings.Repeat("o", W)+"\n", 6) +
		strings.Repeat("o", 30) + "#o\n" + strings.Repeat("o", W) + "\n"
	if got := f.Art(keys); got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

func TestText(t *testing.T) {
	var f Frame
	end := f.Text(font.Big, "hi", 0, 0, White)
	if end != 10 {
		t.Errorf("end = %d", end)
	}
	check(t, &f, art(
		"#...#.###", "#...#..#.", "#...#..#.", "#####..#.",
		"#...#..#.", "#...#..#.", "#...#..#.", "#...#.###"))
}

func TestEqualAndBitmap(t *testing.T) {
	var a, b Frame
	a.Set(3, 2, RGB(0x12, 0x34, 0x56))
	if a.Equal(&b) {
		t.Error("different frames equal")
	}
	b = a
	if !a.Equal(&b) {
		t.Error("copy not equal")
	}
	bm := a.Bitmap()
	if len(bm) != 256 || bm[2*W+3] != 0x123456 || bm[0] != 0 {
		t.Error("bitmap")
	}
}
