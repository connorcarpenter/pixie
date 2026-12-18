package scene

import (
	"bytes"
	"image"
	"image/gif"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

const assetDir = "../../../assets/scenes"

func loadArt(t *testing.T) Art {
	t.Helper()
	entries, err := os.ReadDir(assetDir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(assetDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = data
	}
	art, err := ParseArt(files)
	if err != nil {
		t.Fatal(err)
	}
	return art
}

// Replaces TestFiguresAreEightRowsOfEqualWidthWithKnownColors and
// TestEveryArtKeyHasAColor: figures are .pix files now.
func TestFiguresParseAreEightRowsAndUsePaletteKeys(t *testing.T) {
	entries, _ := os.ReadDir(assetDir)
	if len(entries) != 12 {
		t.Errorf("%d figure files", len(entries))
	}
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(assetDir, e.Name()))
		s, err := sprite.ParsePix(data) // fails on keys outside the palette
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		if s.H != frame.H || len(s.Frames) != 1 {
			t.Errorf("%s: %d rows, %d frames", e.Name(), s.H, len(s.Frames))
		}
	}
	art := loadArt(t)
	for _, sc := range Scenes() {
		for _, n := range append(slices.Clone(sc.Lead), sc.Figures...) {
			if _, ok := art[n]; !ok {
				t.Errorf("scene figure %q has no art", n)
			}
		}
	}
}

func TestTextReplacesName(t *testing.T) {
	s := Scene{Template: "Merry Christmas {name}!", Name: "Katie"}
	if got := s.Text(); got != "Merry Christmas Katie!" {
		t.Errorf("Text() = %q", got)
	}
}

func TestLayoutWidthsAndFigureOrder(t *testing.T) {
	art := loadArt(t)
	s := Scene{Template: "HI", Figures: []string{"cat", "robot"}}
	strip, length, err := s.layout(art)
	if err != nil {
		t.Fatal(err)
	}
	catX := 6 + 4 + textGap
	robotX := catX + art["cat"].W + figureGap
	if want := robotX + art["robot"].W; length != want {
		t.Errorf("length = %d, want %d", length, want)
	}
	if c := strip[image.Pt(catX+6, 0)]; c.text || c.c != sprite.RGB(60, 25, 10) {
		t.Errorf("cat ear cell = %+v", c)
	}
	if c := strip[image.Pt(robotX+3, 2)]; c.c != sprite.RGB(200, 30, 125) {
		t.Errorf("robot face cell = %+v", c)
	}
	if c := strip[image.Pt(0, 0)]; !c.text || c.char != 0 {
		t.Errorf("H top-left cell = %+v", c)
	}
}

func TestLayoutRejectsUnknownCharactersAndFigures(t *testing.T) {
	if _, _, err := (Scene{Template: "José"}).layout(nil); err == nil || !strings.Contains(err.Error(), "'é'") {
		t.Errorf("err = %v", err)
	}
	if _, _, err := (Scene{Template: "A", Figures: []string{"reindeer"}}).layout(loadArt(t)); err == nil {
		t.Error("unknown figure accepted")
	}
}

func TestSnowLoopsSeamlesslyAndStaysOnScreen(t *testing.T) {
	for _, n := range []int{160, 249} {
		if !maps.Equal(Snowflakes(0, n, 12, 7), Snowflakes(n, n, 12, 7)) {
			t.Errorf("n=%d: frame n differs from frame 0", n)
		}
		for k := range n {
			flakes := Snowflakes(k, n, 12, 7)
			if len(flakes) > 12 {
				t.Fatalf("%d flakes", len(flakes))
			}
			for p := range flakes {
				if p.X < 0 || p.X >= frame.W || p.Y < 0 || p.Y >= frame.H {
					t.Fatalf("flake off screen at %v", p)
				}
			}
		}
	}
}

func TestSnowFallsDown(t *testing.T) {
	var ys []int
	for k := range 40 {
		for p := range Snowflakes(k, 249, 1, 3) {
			ys = append(ys, p.Y)
		}
	}
	rises := 0
	for i := 1; i < len(ys); i++ {
		if ys[i] < ys[i-1] {
			rises++
		}
	}
	if len(ys) < 10 || rises > 1 {
		t.Errorf("flake rows over time = %v", ys)
	}
}

func lit(f *frame.Frame) []image.Point {
	var pts []image.Point
	for y := range frame.H {
		for x := range frame.W {
			if f.At(x, y) != frame.Black {
				pts = append(pts, image.Pt(x, y))
			}
		}
	}
	return pts
}

func TestFramesScrollInFromRightAndLeaveBlank(t *testing.T) {
	frames, err := Scene{Template: "HI", DelayMS: 60}.Frames(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 10+textGap+frame.W {
		t.Fatalf("%d frames", len(frames))
	}
	if pts := lit(&frames[0]); len(pts) != 0 {
		t.Errorf("frame 0 lit at %v", pts)
	}
	if pts := lit(&frames[1]); len(pts) != 8 || pts[0].X != 31 {
		t.Errorf("frame 1 lit at %v, want the H left column at x=31", pts)
	}
}

func TestSnowIsBehindText(t *testing.T) {
	plain, _ := Scene{Template: "HI"}.Frames(nil)
	snowy, _ := Scene{Template: "HI", Snow: 30, Seed: 1}.Frames(nil)
	sawSnow := false
	for i := range plain {
		for y := range frame.H {
			for x := range frame.W {
				p, s := plain[i].At(x, y), snowy[i].At(x, y)
				if p != frame.Black && s != p {
					t.Fatalf("frame %d (%d,%d): snow covers text", i, x, y)
				}
				if s == SnowColor {
					sawSnow = true
				}
			}
		}
	}
	if !sawSnow {
		t.Error("no snow drawn")
	}
}

func TestEncodeSavesSceneAndDecodes(t *testing.T) {
	art := loadArt(t)
	s := RobotCoke()
	data, err := s.Encode(art)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := Saved(data)
	if err != nil || !ok {
		t.Fatalf("Saved: ok=%v err=%v", ok, err)
	}
	if got.Text() != "Merry Christmas!" || len(got.Figures) != len(s.Figures) {
		t.Errorf("saved scene = %+v", got)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	frames, _ := s.Frames(art)
	if len(g.Image) != len(frames) || g.Delay[0] != 6 || g.LoopCount != 0 {
		t.Errorf("frames=%d delay=%d loop=%d", len(g.Image), g.Delay[0], g.LoopCount)
	}
	for _, k := range []int{0, len(frames) / 2} {
		for y := range frame.H {
			for x := range frame.W {
				r, gr, b, _ := g.Image[k].At(x, y).RGBA()
				if c := frames[k].At(x, y); c != sprite.RGB(uint8(r>>8), uint8(gr>>8), uint8(b>>8)) {
					t.Fatalf("frame %d (%d,%d) decodes as a different colour", k, x, y)
				}
			}
		}
	}
}

func TestSavedReportsMissingScene(t *testing.T) {
	frames, _ := Scene{Template: "A"}.Frames(nil)
	plain, err := gifcodec.EncodeFrames(frames, 60)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Saved(plain); ok || err != nil {
		t.Errorf("ok=%v err=%v", ok, err)
	}
	if _, _, err := Saved([]byte("PNG")); err == nil {
		t.Error("non-GIF accepted")
	}
}

func TestTextWithAndWithoutName(t *testing.T) {
	s := RobotCoke()
	if s.Name != "" || s.Text() != "Merry Christmas!" {
		t.Errorf("default text = %q (name %q)", s.Text(), s.Name)
	}
	s.Name = "Katie"
	if s.Text() != "Merry Christmas Katie!" {
		t.Errorf("text = %q", s.Text())
	}
	s.Template, s.Name = "{name}", ""
	if s.Text() != "" {
		t.Errorf("text = %q", s.Text())
	}
}

func TestBannerLayoutPutsLeadRopeAndBannerBeforeText(t *testing.T) {
	art := loadArt(t)
	s := Scene{Template: "I", Lead: []string{"plane"}, Banner: true, Small: true}
	strip, length, err := s.layout(art)
	if err != nil {
		t.Fatal(err)
	}
	planeW := art["plane"].W
	for i := 0; i < ropeLen; i++ {
		if c := strip[image.Pt(planeW+i, ropeRow)]; c.c != RopeColor {
			t.Errorf("rope pixel %d = %+v", i, c)
		}
	}
	bannerStart := planeW + ropeLen
	rows, _ := font.Small.Glyph('I')
	bannerEnd := bannerStart + bannerPad + len(rows[0]) + 1 + bannerPad - 1
	for y := 0; y < frame.H; y++ {
		for x := bannerStart; x < bannerEnd; x++ {
			c, ok := strip[image.Pt(x, y)]
			if !ok || (!c.text && c.c != BannerColor) {
				t.Fatalf("banner hole at %d,%d: %+v", x, y, c)
			}
		}
		if _, ok := strip[image.Pt(bannerEnd, y)]; ok {
			t.Errorf("banner runs past %d", bannerEnd)
		}
	}
	for y, want := range []bool{false, true, true, true, true, true, true, false} {
		if c := strip[image.Pt(bannerStart+bannerPad+1, y)]; c.text != want {
			t.Errorf("row %d: text=%v, want %v (6-pixel text centered on the banner)", y, c.text, want)
		}
	}
	if length != bannerEnd+textGap {
		t.Errorf("length = %d, want %d", length, bannerEnd+textGap)
	}
}

func TestBuiltinScenesRenderAndKeepTheirScene(t *testing.T) {
	art := loadArt(t)
	for file, s := range Scenes() {
		data, err := s.Encode(art)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		got, saved, err := Saved(data)
		if err != nil || !saved || got.Banner != s.Banner || len(got.Lead) != len(s.Lead) || got.Text() != "Merry Christmas!" {
			t.Errorf("%s: saved=%v err=%v scene=%+v", file, saved, err, got)
		}
	}
}

func TestHotCocoaSceneShowsCocoa(t *testing.T) {
	s, ok := Scenes()["hot-cocoa.gif"]
	if !ok || !slices.Contains(s.Figures, "cocoa") || slices.Contains(s.Figures, "lemonade") {
		t.Errorf("hot-cocoa.gif scene = %+v, ok=%v", s, ok)
	}
}
