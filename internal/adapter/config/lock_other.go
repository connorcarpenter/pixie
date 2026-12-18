//go:build !unix

package config

import "sync"

var mu sync.Mutex

// lock serializes updates within this process only: there is no flock.
func lock(string) (func(), error) {
	mu.Lock()
	return mu.Unlock, nil
}
