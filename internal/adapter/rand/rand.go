// Package rand is port.Rand over crypto/rand (seeds for apps, §6.5).
package rand

import (
	"crypto/rand"
	"encoding/binary"

	"github.com/connorcarpenter/pixie/internal/port"
)

// Crypto reads crypto/rand.
type Crypto struct{}

var _ port.Rand = Crypto{}

// Uint64 returns 64 random bits.
func (Crypto) Uint64() uint64 {
	var b [8]byte
	rand.Read(b[:]) // never fails (Go 1.24+)
	return binary.LittleEndian.Uint64(b[:])
}
