package common

import (
	"errors"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

func TestNeedAppHost(t *testing.T) {
	c := &porttest.Clock{}
	if h, err := NeedAppHost(c); err != nil || h == nil {
		t.Fatalf("awtrix: %v", err)
	}
	if _, err := NeedAppHost(porttest.StockClock{C: c}); !errors.Is(err, ErrNeedsAwtrix) {
		t.Fatalf("stock: %v", err)
	}
}
