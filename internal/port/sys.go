package port

import (
	"context"

	"github.com/connorcarpenter/pixie/internal/core/tz"
)

// SysProbe is what doctor reads and runs on this computer.
type SysProbe interface {
	LookPath(name string) (string, error)
	User() string
	// InGroup reports whether the user is a listed member of group.
	InGroup(group string) (bool, error)
	// CanOpen reports whether this login session can open a serial port.
	CanOpen(port string) bool
	// Run runs a program with the terminal's output.
	Run(ctx context.Context, name string, args ...string) error
}

// TimeAPI checks the stock firmware's time service.
type TimeAPI interface {
	Check(ctx context.Context) error
}

// ZoneSource reads time zones on this computer.
type ZoneSource interface {
	Local() (tz.Zone, error)
	Lookup(name string) (tz.Zone, error)
}
