// Package doctor checks (and repairs) this computer: esptool, the dialout
// group, the USB connection and the clock on the network.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
)

// Env is what the checks use.
type Env struct {
	Sys     port.SysProbe
	Flasher port.Flasher // USB ports
	Clocks  clocks.Resolver
	Host    string // --ip; empty: search the network
}

// Run runs every check; with fix it repairs what it can.
func Run(ctx context.Context, env Env, fix bool) []health.Result {
	ports := env.Flasher.Ports()
	return []health.Result{
		checkEsptool(ctx, env.Sys, fix),
		checkDialout(ctx, env.Sys, ports, fix),
		checkUSB(ports),
		checkNetwork(ctx, env),
	}
}

func checkEsptool(ctx context.Context, sys port.SysProbe, fix bool) health.Result {
	r := health.Result{Name: "esptool"}
	if p, err := sys.LookPath("esptool"); err == nil {
		r.Detail = p
		return r
	}
	if !fix {
		r.Rating, r.Detail = health.Fail, "esptool is not installed; run pixie doctor --fix, or: uv tool install esptool"
		return r
	}
	has := func(name string) bool { _, err := sys.LookPath(name); return err == nil }
	var err error
	switch {
	case has("uv"):
		err = sys.Run(ctx, "uv", "tool", "install", "esptool")
	case has("pipx"):
		err = sys.Run(ctx, "pipx", "install", "esptool")
	default:
		err = errors.New("neither uv nor pipx is installed; install uv from https://docs.astral.sh/uv/")
	}
	if err == nil {
		if p, lerr := sys.LookPath("esptool"); lerr == nil {
			return health.Result{Name: r.Name, Detail: "installed at " + p, Fixed: true}
		}
		err = errors.New("esptool is installed, but not on PATH; add ~/.local/bin to PATH")
	}
	r.Rating, r.Detail = health.Fail, err.Error()
	return r
}

func checkDialout(ctx context.Context, sys port.SysProbe, ports []string, fix bool) health.Result {
	r := health.Result{Name: "dialout group"}
	user := sys.User()
	in, err := sys.InGroup("dialout")
	if err != nil {
		r.Rating, r.Detail = health.Fail, err.Error()
		return r
	}
	if !in && fix {
		if err := sys.Run(ctx, "sudo", "usermod", "-aG", "dialout", user); err != nil {
			r.Rating, r.Detail = health.Fail, err.Error()
			return r
		}
		r.Fixed = true
		in, _ = sys.InGroup("dialout")
	}
	if !in {
		r.Rating, r.Detail = health.Fail, fmt.Sprintf("%s is not in the dialout group; run pixie doctor --fix", user)
		return r
	}
	for _, p := range ports {
		if !sys.CanOpen(p) {
			r.Rating = health.Warn
			r.Detail = fmt.Sprintf("%s is in dialout, but this login session is not; log out and log in again (pixie uses sg dialout until then)", user)
			return r
		}
	}
	r.Detail = user + " is in dialout"
	return r
}

func checkUSB(ports []string) health.Result {
	r := health.Result{Name: "USB connection"}
	switch len(ports) {
	case 0:
		r.Rating, r.Detail = health.Warn, "no clock on USB (CH340 1a86:7523); connect it with a data cable, not a charge-only cable, directly to the computer, and turn it on"
	case 1:
		r.Detail = ports[0]
	default:
		r.Rating, r.Detail = health.Warn, "more than one CH340 port ("+strings.Join(ports, ", ")+"); choose one with --port"
	}
	return r
}

func checkNetwork(ctx context.Context, env Env) health.Result {
	r := health.Result{Name: "network"}
	var found []port.ClockInfo
	if env.Host != "" {
		f, err := env.Clocks.Resolve(ctx, clocks.Request{Host: env.Host})
		if err != nil {
			r.Rating, r.Detail = health.Warn, err.Error()+"; run pixie setup (or pixie setup --awtrix3)"
			return r
		}
		found = []port.ClockInfo{f.Info}
	} else {
		all, err := env.Clocks.Discover(ctx)
		if err != nil {
			r.Rating, r.Detail = health.Fail, err.Error()
			return r
		}
		for _, f := range all {
			found = append(found, f.Info)
		}
	}
	if len(found) == 0 {
		r.Rating, r.Detail = health.Warn, "no clock found on the local network; run pixie setup (or pixie setup --awtrix3)"
		return r
	}
	var parts []string
	for _, c := range found {
		parts = append(parts, fmt.Sprintf("%s firmware %s at %s", c.Kind, c.Version, c.Host))
	}
	r.Detail = strings.Join(parts, "; ")
	return r
}

// Report writes one line per result and returns an error if any failed.
func Report(printf func(format string, args ...any), results []health.Result) error {
	failed := 0
	for _, r := range results {
		mark := map[health.Rating]string{health.OK: "ok  ", health.Warn: "warn", health.Fail: "FAIL"}[r.Rating]
		if r.Fixed && r.Rating == health.OK {
			mark = "fixd"
		}
		printf("[%s] %-15s %s\n", mark, r.Name, r.Detail)
		if r.Rating == health.Fail {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d check(s) failed", failed)
	}
	return nil
}
