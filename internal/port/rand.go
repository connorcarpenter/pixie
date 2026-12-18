package port

// Rand is a source of unpredictable numbers (crypto/rand in the adapter).
type Rand interface {
	Uint64() uint64
}
