package appkit

import (
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/frame"
)

type nop struct{}

func (nop) TickEvery() int                 { return 200 }
func (nop) Init() []Effect                 { return nil }
func (nop) Update(Msg) []Effect            { return nil }
func (nop) View(*frame.Frame)              {}
func newNop(uint64, map[string]string) App { return nop{} }

func TestRegistry(t *testing.T) {
	a := Info{ID: "a", Name: "A", New: newNop}
	b := Info{ID: "b", Name: "B", New: newNop}
	r, err := NewRegistry(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.All(); len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Errorf("All = %v", got)
	}
	if in, ok := r.Get("b"); !ok || in.Name != "B" {
		t.Error("Get(b)")
	}
	if _, ok := r.Get("c"); ok {
		t.Error("Get(c)")
	}
	for name, bad := range map[string][]Info{
		"twice":   {a, a},
		"dot":     {{ID: "a.b", Name: "x", New: newNop}},
		"empty":   {{Name: "x", New: newNop}},
		"no name": {{ID: "x", New: newNop}},
		"no new":  {{ID: "x", Name: "x"}},
		"none":    nil,
	} {
		if _, err := NewRegistry(bad...); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

const twoFrames = `size 1x1
palette r #FF0000
palette g #00FF00
frame 100ms
r
frame 50ms
g
`

func TestFrameAt(t *testing.T) {
	s := MustPix(twoFrames)
	red, green := s.Frames[0], s.Frames[1]
	for ms, want := range map[int]any{0: red, 99: red, 100: green, 149: green, 150: red, 260: green, -1: green} {
		if got := FrameAt(s, ms); got.At(0, 0) != want.(interface{ At(int, int) frame.Color }).At(0, 0) {
			t.Errorf("FrameAt(%d) wrong", ms)
		}
	}
}

func TestMustPixPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(error).Error(), "line") {
			t.Errorf("recover = %v", r)
		}
	}()
	MustPix("nonsense")
}
