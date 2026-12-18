// Package prng is a small deterministic random number generator (PCG32,
// XSH-RR). Every peer in a lockstep game gets the same numbers from the same
// seed on every platform, which math/rand does not promise across Go versions.
package prng

import "math/bits"

const multiplier = 6364136223846793005

// PCG is a PCG32 generator. The zero value is not useful; use New.
type PCG struct {
	state uint64
	inc   uint64
}

// New returns a generator seeded with seed; the stream is chosen from the
// seed as well.
func New(seed uint64) *PCG { return NewStream(seed, seed) }

// NewStream returns a generator with the given initial state and stream, as
// pcg32_srandom_r in the reference implementation.
func NewStream(state, stream uint64) *PCG {
	p := &PCG{inc: stream<<1 | 1}
	p.Uint32()
	p.state += state
	p.Uint32()
	return p
}

// Uint32 returns the next 32 random bits.
func (p *PCG) Uint32() uint32 {
	old := p.state
	p.state = old*multiplier + p.inc
	xorshifted := uint32(((old >> 18) ^ old) >> 27)
	rot := int(old >> 59)
	return bits.RotateLeft32(xorshifted, -rot)
}

// IntN returns a uniform number in [0, n), using Lemire's method with
// rejection so there is no modulo bias. It panics if n <= 0.
func (p *PCG) IntN(n int) int {
	if n <= 0 || uint64(n) > 1<<32 {
		panic("prng: IntN argument out of range")
	}
	bound := uint32(n)
	if uint64(n) == 1<<32 {
		return int(p.Uint32())
	}
	m := uint64(p.Uint32()) * uint64(bound)
	if low := uint32(m); low < bound {
		threshold := -bound % bound
		for low < threshold {
			m = uint64(p.Uint32()) * uint64(bound)
			low = uint32(m)
		}
	}
	return int(m >> 32)
}

// State returns the generator's state, so a game can be saved and resumed.
func (p *PCG) State() (state, inc uint64) { return p.state, p.inc }
