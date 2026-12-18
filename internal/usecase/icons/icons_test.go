package icons

import (
	"errors"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

const dot = "size 1x1\npalette r #FF0000\nframe 100ms\nr\n"
const green = "size 1x1\npalette g #00FF00\nframe 100ms\ng\n"

type files struct {
	icons map[string][]byte
	disk  map[string][]byte
}

func (f files) Icons() (map[string][]byte, error) { return f.icons, nil }
func (f files) IconDir() string                    { return "/home/u/.config/pixie/icons" }
func (f files) ReadFile(p string) ([]byte, error) {
	if d, ok := f.disk[p]; ok {
		return d, nil
	}
	return nil, errors.New("no such file")
}

func gifOf(t *testing.T, src string) []byte {
	t.Helper()
	s, err := sprite.ParsePix([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	g, err := gifcodec.EncodeSprite(s)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestUserIconsOverrideBuiltinsByName(t *testing.T) {
	r := Registry{
		Builtin: map[string][]byte{"heart.pix": []byte(dot), "star.pix": []byte(dot)},
		User:    files{icons: map[string][]byte{"heart.gif": gifOf(t, green), "cat.pix": []byte(green), "notes.txt": []byte("x")}},
	}
	list, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ic := range list {
		got = append(got, ic.Name+":"+string(ic.Source))
	}
	if strings.Join(got, " ") != "cat:user heart:user star:built-in" {
		t.Errorf("list = %v", got)
	}
	h, err := r.Find("heart")
	if err != nil || h.Sprite.Frames[0].At(0, 0) != sprite.RGB(0, 255, 0) {
		t.Errorf("heart = %+v, %v", h, err)
	}
}

func TestPixWinsOverGIFOfTheSameUserName(t *testing.T) {
	r := Registry{User: files{icons: map[string][]byte{"a.gif": gifOf(t, dot), "a.pix": []byte(green)}}}
	ic, err := r.Find("a")
	if err != nil || ic.Sprite.Frames[0].At(0, 0) != sprite.RGB(0, 255, 0) {
		t.Errorf("a = %+v, %v", ic, err)
	}
}

func TestPathsAreReadAsFiles(t *testing.T) {
	r := Registry{Builtin: map[string][]byte{"x.pix": []byte(dot)},
		User: files{disk: map[string][]byte{"cake.gif": gifOf(t, green), "./x.pix": []byte(green)}}}
	for _, v := range []string{"cake.gif", "./x.pix"} {
		ic, err := r.Find(v)
		if err != nil || ic.Source != File || len(ic.GIF) == 0 {
			t.Errorf("%s: %+v %v", v, ic, err)
		}
	}
	if _, err := r.Find("missing.gif"); err == nil {
		t.Error("missing file found")
	}
}

func TestUnknownNameListsIcons(t *testing.T) {
	r := Registry{Builtin: map[string][]byte{"heart.pix": []byte(dot)}}
	_, err := r.Find("hart")
	if err == nil || !strings.Contains(err.Error(), "heart") {
		t.Errorf("err = %v", err)
	}
	if g, err := r.GIF(""); g != nil || err != nil {
		t.Errorf("empty value: %v %v", g, err)
	}
}

func TestBadFilesNameTheFile(t *testing.T) {
	r := Registry{User: files{icons: map[string][]byte{"bad.pix": []byte("size 9\n"), "worse.gif": []byte("no")}}}
	if _, err := r.Find("bad"); err == nil || !strings.Contains(err.Error(), "bad.pix") || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("err = %v", err)
	}
	if _, err := r.Find("worse"); err == nil || !strings.Contains(err.Error(), "worse.gif") {
		t.Errorf("err = %v", err)
	}
}

func TestArtDrawsLettersAndLegend(t *testing.T) {
	s, _ := sprite.ParsePix([]byte("size 3x1\npalette . #000000\npalette r #FF0000\npalette g #00FF00\nframe 100ms\nr.g\n"))
	if got := Art(s); got != "a.b\na #FF0000\nb #00FF00\n" {
		t.Errorf("art = %q", got)
	}
}
