// Package common holds helpers shared by the use cases.
package common

import (
	"errors"

	"github.com/connorcarpenter/pixie/internal/port"
)

// ErrNeedsAwtrix is returned for commands that only AWTRIX 3 can run.
var ErrNeedsAwtrix = errors.New("this needs AWTRIX 3 firmware on the clock; run: pixie flash --awtrix3")

// NeedAppHost returns c as an AppHost, or ErrNeedsAwtrix.
func NeedAppHost(c port.Clock) (port.AppHost, error) {
	if h, ok := c.(port.AppHost); ok {
		return h, nil
	}
	return nil, ErrNeedsAwtrix
}
