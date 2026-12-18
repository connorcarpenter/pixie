// Package flash picks the USB port and writes firmware.
package flash

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/connorcarpenter/pixie/internal/port"
)

// ErrNoEsptool means esptool is not on PATH.
var ErrNoEsptool = errors.New("esptool is not installed; run: pixie doctor --fix")

// Port returns the given port, or the only clock on USB.
func Port(f port.Flasher, given string) (string, error) {
	if given != "" {
		return given, nil
	}
	ports := f.Ports()
	switch len(ports) {
	case 0:
		return "", errors.New("no clock on USB; connect it with a data cable and turn it on, or give --port")
	case 1:
		return ports[0], nil
	}
	return "", fmt.Errorf("more than one clock on USB (%s); choose one with --port", strings.Join(ports, ", "))
}

// Check fails when esptool is missing.
func Check(sys port.SysProbe) error {
	if _, err := sys.LookPath("esptool"); err != nil {
		return ErrNoEsptool
	}
	return nil
}

// Write writes the parts to the port.
func Write(ctx context.Context, f port.Flasher, p string, parts []port.Part, o port.FlashOptions) error {
	return f.Write(ctx, p, parts, o)
}
