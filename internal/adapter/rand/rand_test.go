package rand

import "testing"

func TestDiffers(t *testing.T) {
	if a, b := (Crypto{}).Uint64(), (Crypto{}).Uint64(); a == b {
		t.Error("two equal draws")
	}
}
