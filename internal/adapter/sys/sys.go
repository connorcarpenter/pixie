// Package sys is this computer: the doctor probes (port.SysProbe) and the
// system zone database (port.ZoneSource).
package sys

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Probe is the port.SysProbe of this computer.
type Probe struct {
	UserName  string
	GroupFile string
}

var _ port.SysProbe = Probe{}

// NewProbe returns the probe for the current user.
func NewProbe() Probe {
	name := os.Getenv("USER")
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return Probe{UserName: name, GroupFile: "/etc/group"}
}

// LookPath finds a program on PATH.
func (Probe) LookPath(name string) (string, error) { return exec.LookPath(name) }

// User is the login name.
func (p Probe) User() string { return p.UserName }

// InGroup reports whether the user is a listed member of group in the
// group file.
func (p Probe) InGroup(group string) (bool, error) { return InGroup(p.GroupFile, group, p.UserName) }

// InGroup reports whether user is a listed member of group in an
// /etc/group file.
func InGroup(groupFile, group, user string) (bool, error) {
	f, err := os.Open(groupFile)
	if err != nil {
		return false, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) == 4 && fields[0] == group {
			for _, m := range strings.Split(fields[3], ",") {
				if m == user {
					return true, nil
				}
			}
			return false, nil
		}
	}
	return false, sc.Err()
}

// CanOpen reports whether this process may read and write the port. It
// does not open the port, because an open can reset the clock.
func (Probe) CanOpen(port string) bool { return syscall.Access(port, 0x6) == nil }

// Run runs a program with this process's terminal.
func (Probe) Run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// Zones is the system zone database: port.ZoneSource.
type Zones struct {
	Dir       string // /usr/share/zoneinfo
	LocalFile string // /etc/localtime
}

var _ port.ZoneSource = Zones{}

// SystemZones returns the zone database of this computer.
func SystemZones() Zones { return Zones{Dir: "/usr/share/zoneinfo", LocalFile: "/etc/localtime"} }

// Local returns the zone of this computer, named after the file its
// /etc/localtime link points at.
func (z Zones) Local() (tz.Zone, error) {
	name := "Local"
	if target, err := filepath.EvalSymlinks(z.LocalFile); err == nil {
		if rel, err := filepath.Rel(z.Dir, target); err == nil && !strings.HasPrefix(rel, "..") {
			name = rel
		}
	}
	return z.read(name, z.LocalFile)
}

// Lookup returns the zone with the IANA name; "" is the local zone.
func (z Zones) Lookup(name string) (tz.Zone, error) {
	if name == "" {
		return z.Local()
	}
	if strings.Contains(name, "..") || filepath.IsAbs(name) {
		return tz.Zone{}, fmt.Errorf("bad time zone name %q", name)
	}
	return z.read(name, filepath.Join(z.Dir, name))
}

func (z Zones) read(name, file string) (tz.Zone, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return tz.Zone{}, fmt.Errorf("read time zone: %w", err)
	}
	return tz.FromTZif(name, data)
}
