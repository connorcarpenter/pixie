// Package clocks finds the clock a command talks to (spec §5.5) and
// remembers clocks in the config.
package clocks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

// ErrNoChoice means several clocks answered and none was chosen; a retry
// cannot fix it.
var ErrNoChoice = errors.New("more than one clock found; choose one with --ip or --clock")

// Chooser asks which of several clocks to use and returns its index. A nil
// Chooser makes several clocks an error.
type Chooser func(found []port.ClockInfo) (int, error)

// Resolver finds clocks.
type Resolver struct {
	Opener  port.ClockOpener
	Disc    port.Discoverer
	Config  port.ConfigStore
	Log     port.Log
	Choose  Chooser
	Timeout time.Duration // per remembered-clock check; 0: 1 s
}

// Request says which clock a command wants.
type Request struct {
	Host  string    // --ip: used as is, never remembered
	Clock string    // --clock: a remembered name
	Want  port.Kind // "": any firmware
}

// Found is a clock that answered.
type Found struct {
	Clock port.Clock
	Info  port.ClockInfo
	// Remember is set when the clock was found without --ip; Commit
	// makes it the default after the command succeeds.
	Remember bool
}

// Describe returns one line about a clock for lists and messages.
func Describe(c port.ClockInfo) string {
	name := c.Name
	if name == "" {
		name = "-"
	}
	return fmt.Sprintf("%-15s  %-7s %-8s %s", c.Host, c.Kind, c.Version, name)
}

func (r Resolver) logf(format string, args ...any) {
	if r.Log != nil {
		r.Log.Logf(port.Debug, format, args...)
	}
}

func (r Resolver) open(ctx context.Context, host string) (Found, error) {
	c, err := r.Opener.Open(ctx, port.Target{Host: host})
	if err != nil {
		return Found{}, err
	}
	info, err := c.Info(ctx)
	if err != nil {
		return Found{}, err
	}
	if info.Host == "" {
		info.Host = host
	}
	return Found{Clock: c, Info: info}, nil
}

func wrongKind(info port.ClockInfo, want port.Kind) error {
	return fmt.Errorf("the clock at %s runs %s firmware, not %s", info.Host, info.Kind, want)
}

// Resolve finds the clock of req: --ip, then --clock or the default
// clock, then discovery and the /24 scan.
func (r Resolver) Resolve(ctx context.Context, req Request) (Found, error) {
	if req.Host != "" {
		f, err := r.open(ctx, req.Host)
		if err == nil && req.Want != "" && f.Info.Kind != req.Want {
			err = wrongKind(f.Info, req.Want)
		}
		return f, err
	}
	cfg, err := r.Config.Load()
	if err != nil {
		return Found{}, err
	}
	var want *port.RememberedClock
	name := req.Clock
	if name == "" {
		name = cfg.Default
	}
	if name != "" {
		want = cfg.Clock(name)
		if want == nil && req.Clock != "" {
			return Found{}, fmt.Errorf("no remembered clock named %q; see pixie clocks", req.Clock)
		}
	}
	if want != nil {
		if f, ok := r.check(ctx, *want); ok {
			if req.Want != "" && f.Info.Kind != req.Want {
				return Found{}, wrongKind(f.Info, req.Want)
			}
			f.Remember = true
			return f, nil
		}
		r.logf("remembered clock %s does not answer at %s; searching", want.Name, want.Host)
	}
	found, err := r.Discover(ctx)
	if err != nil {
		return Found{}, err
	}
	if req.Clock != "" {
		// --clock names one clock: only its id (or, for stock, nothing
		// better than its old address) will do.
		found = slices.DeleteFunc(found, func(f Found) bool { return !same(*want, f.Info) })
		if len(found) == 0 {
			return Found{}, fmt.Errorf("clock %s not found on the local network", req.Clock)
		}
	}
	f, err := r.pick(found, req.Want)
	if err != nil {
		return Found{}, err
	}
	f.Remember = true
	return f, nil
}

// same reports whether info is the remembered clock: same id, or for
// clocks without an id, same address.
func same(rc port.RememberedClock, info port.ClockInfo) bool {
	if rc.ID != "" || info.ID != "" {
		return rc.ID == info.ID
	}
	return rc.Host == info.Host
}

// check asks the remembered clock at its address, within the timeout.
func (r Resolver) check(ctx context.Context, rc port.RememberedClock) (Found, bool) {
	d := r.Timeout
	if d == 0 {
		d = time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	f, err := r.open(cctx, rc.Host)
	if err != nil || !same(rc, f.Info) {
		return Found{}, false
	}
	return f, true
}

// Discover returns the clocks that answer a broadcast, or else the /24
// scan. Remembered ids at new addresses are updated in the config.
func (r Resolver) Discover(ctx context.Context) ([]Found, error) {
	hosts, err := r.Disc.Broadcast(ctx)
	if err != nil {
		r.logf("discovery broadcast: %v", err)
	}
	found := r.openAll(ctx, hosts)
	if len(found) == 0 {
		if hosts, err = r.Disc.Scan(ctx); err != nil {
			return nil, err
		}
		found = r.openAll(ctx, hosts)
	}
	r.moved(found)
	return found, nil
}

func (r Resolver) openAll(ctx context.Context, hosts []string) []Found {
	var found []Found
	seen := map[string]bool{}
	for _, h := range hosts {
		if seen[h] {
			continue
		}
		seen[h] = true
		if f, err := r.open(ctx, h); err == nil {
			found = append(found, f)
		} else {
			r.logf("%s: %v", h, err)
		}
	}
	slices.SortFunc(found, func(a, b Found) int { return strings.Compare(a.Info.Host, b.Info.Host) })
	return found
}

// moved updates the address of remembered clocks found elsewhere.
func (r Resolver) moved(found []Found) {
	if r.Config == nil {
		return
	}
	err := r.Config.Update(func(c *port.Config) error {
		for _, f := range found {
			for i := range c.Clocks {
				if f.Info.ID != "" && c.Clocks[i].ID == f.Info.ID {
					c.Clocks[i].Host = f.Info.Host
				}
			}
		}
		return nil
	})
	if err != nil {
		r.logf("update config: %v", err)
	}
}

func (r Resolver) pick(all []Found, want port.Kind) (Found, error) {
	var found []Found
	for _, f := range all {
		if want == "" || f.Info.Kind == want {
			found = append(found, f)
		}
	}
	switch {
	case len(found) == 0 && len(all) > 0:
		return Found{}, fmt.Errorf("no clock with %s firmware found; found: %s", want, all[0].Info.Host)
	case len(found) == 0:
		return Found{}, errors.New("no clock found on the local network; give its address with --ip")
	case len(found) == 1:
		return found[0], nil
	}
	infos := make([]port.ClockInfo, len(found))
	var list strings.Builder
	for i, f := range found {
		infos[i] = f.Info
		fmt.Fprintf(&list, "  %d) %s\n", i+1, Describe(f.Info))
	}
	if r.Choose == nil {
		return Found{}, fmt.Errorf("%w:\n%s", ErrNoChoice, list.String())
	}
	i, err := r.Choose(infos)
	if err != nil {
		return Found{}, fmt.Errorf("%w: %v", ErrNoChoice, err)
	}
	if i < 0 || i >= len(found) {
		return Found{}, fmt.Errorf("%w: no clock %d", ErrNoChoice, i+1)
	}
	return found[i], nil
}

// Commit remembers a clock found without --ip and makes it the default.
// Commands call it after they succeed.
func (r Resolver) Commit(f Found) error {
	if !f.Remember {
		return nil
	}
	return r.Config.Update(func(c *port.Config) error {
		rc := RememberedFrom(f.Info)
		for i := range c.Clocks {
			if same(c.Clocks[i], f.Info) {
				c.Clocks[i].Host, c.Clocks[i].Kind = rc.Host, rc.Kind
				c.Default = c.Clocks[i].Name
				return nil
			}
		}
		for c.Clock(rc.Name) != nil {
			rc.Name += "-2"
		}
		c.Clocks = append(c.Clocks, rc)
		c.Default = rc.Name
		return nil
	})
}

// RememberedFrom returns the config entry of a clock: named after its id,
// or its address when it has none.
func RememberedFrom(info port.ClockInfo) port.RememberedClock {
	name := info.ID
	if name == "" {
		name = info.Host
	}
	return port.RememberedClock{ID: info.ID, Name: name, Host: info.Host, Kind: info.Kind}
}

// Forget removes a remembered clock.
func Forget(store port.ConfigStore, name string) error {
	return store.Update(func(c *port.Config) error {
		i := slices.IndexFunc(c.Clocks, func(rc port.RememberedClock) bool { return rc.Name == name })
		if i < 0 {
			return fmt.Errorf("no remembered clock named %q", name)
		}
		c.Clocks = slices.Delete(c.Clocks, i, i+1)
		if c.Default == name {
			c.Default = ""
		}
		return nil
	})
}

// Rename renames a remembered clock.
func Rename(store port.ConfigStore, old, name string) error {
	if name == "" {
		return errors.New("give a new name")
	}
	return store.Update(func(c *port.Config) error {
		rc := c.Clock(old)
		if rc == nil {
			return fmt.Errorf("no remembered clock named %q", old)
		}
		if c.Clock(name) != nil {
			return fmt.Errorf("a clock named %q exists", name)
		}
		rc.Name = name
		if c.Default == old {
			c.Default = name
		}
		return nil
	})
}
