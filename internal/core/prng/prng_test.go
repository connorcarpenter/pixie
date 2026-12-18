package prng

import (
	"slices"
	"testing"
)

// The reference vector of pcg32-demo (pcg32_srandom_r(&rng, 42u, 54u)).
func TestMatchesReferenceImplementation(t *testing.T) {
	p := NewStream(42, 54)
	want := []uint32{0xa15c02b7, 0x7b47f409, 0xba1d3330, 0x83d2f293, 0xbfa4784b, 0xcbed606e}
	for i, w := range want {
		if got := p.Uint32(); got != w {
			t.Fatalf("output %d = %#x, want %#x", i, got, w)
		}
	}
}

func first10(seed uint64) []uint32 {
	p := New(seed)
	out := make([]uint32, 10)
	for i := range out {
		out[i] = p.Uint32()
	}
	return out
}

// Golden outputs: these must never change, or saved games and lockstep
// peers on different versions would disagree.
func TestGolden(t *testing.T) {
	for seed, want := range goldens {
		if got := first10(seed); !slices.Equal(got, want) {
			t.Errorf("seed %d: got %#x\nwant %#x", seed, got, want)
		}
	}
}

func TestIntNIsInRangeAndCoversIt(t *testing.T) {
	p := New(7)
	seen := map[int]int{}
	for range 6000 {
		v := p.IntN(6)
		if v < 0 || v >= 6 {
			t.Fatalf("IntN(6) = %d", v)
		}
		seen[v]++
	}
	for v := range 6 {
		if seen[v] < 800 {
			t.Errorf("value %d seen %d times out of 6000", v, seen[v])
		}
	}
	if New(1).IntN(1) != 0 {
		t.Error("IntN(1) != 0")
	}
}

func TestIntNPanicsOnBadBound(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	New(1).IntN(0)
}

func TestSameSeedSameStream(t *testing.T) {
	if !slices.Equal(first10(99), first10(99)) || slices.Equal(first10(99), first10(100)) {
		t.Error("seeding is not deterministic or ignores the seed")
	}
}
