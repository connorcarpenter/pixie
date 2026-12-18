package flash

import (
	"errors"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

func TestPort(t *testing.T) {
	f := &porttest.Flasher{}
	if _, err := Port(f, ""); err == nil || !strings.Contains(err.Error(), "data cable") {
		t.Errorf("none: %v", err)
	}
	f.USB = []string{"/dev/ttyUSB0"}
	if p, err := Port(f, ""); p != "/dev/ttyUSB0" || err != nil {
		t.Errorf("one: %q %v", p, err)
	}
	f.USB = append(f.USB, "/dev/ttyUSB1")
	if _, err := Port(f, ""); err == nil || !strings.Contains(err.Error(), "--port") {
		t.Errorf("two: %v", err)
	}
	if p, _ := Port(f, "/dev/x"); p != "/dev/x" {
		t.Errorf("given: %q", p)
	}
}

func TestCheck(t *testing.T) {
	if err := Check(&porttest.Sys{}); !errors.Is(err, ErrNoEsptool) {
		t.Errorf("err = %v", err)
	}
	if err := Check(&porttest.Sys{Tools: map[string]bool{"esptool": true}}); err != nil {
		t.Errorf("err = %v", err)
	}
}
