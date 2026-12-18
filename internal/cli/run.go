package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/buttons"
	"github.com/connorcarpenter/pixie/internal/adapter/emulator"
	"github.com/connorcarpenter/pixie/internal/adapter/rand"
	"github.com/connorcarpenter/pixie/internal/apps"
	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
	runs "github.com/connorcarpenter/pixie/internal/usecase/run"
)

// runCmd returns the run command, which runs interactive apps on the clock.
func runCmd(app *App) *cobra.Command {
	var (
		t         target
		listen    int
		yes       bool
		reset     bool
		uninstall bool
		emulated  bool
	)
	cmd := &cobra.Command{
		Use:   "run [app]",
		Short: "Run interactive apps (Desktop, Snake, Clock) on the clock (AWTRIX 3 only)",
		Long: "run turns the clock into a little computer driven by this one: it draws\n" +
			"every frame here and sends it to the clock, and the clock's buttons come\n" +
			"back to pixie. The Desktop lets you pick an app with left/right and start\n" +
			"it with the middle button; hold the middle button to go back. Quit on the\n" +
			"Desktop, or Ctrl+C here, ends the run and restores the clock.\n\n" +
			"While running, pixie replaces any other notification on the clock, and\n" +
			"the clock's own button actions are blocked. Installing the button\n" +
			"callback restarts the clock (and once more at exit). pixie listens for\n" +
			"button presses on TCP port --listen; a firewall must let the clock in.\n\n" +
			"Button input has not yet been verified on real hardware.\n\n" +
			"If pixie crashes, run: pixie run --reset",
		Example: "  pixie run\n  pixie run snake --yes\n  pixie run --emulator\n  pixie run --reset",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := ""
			reg := apps.Registry()
			if len(args) == 1 {
				if _, ok := reg.Get(args[0]); !ok {
					return fmt.Errorf("no app %q; the apps are: %s", args[0], appIDs(reg.All()))
				}
				start = args[0]
			}
			if emulated {
				return app.runEmulated(cmd.Context(), start)
			}
			if reset && uninstall {
				return errors.New("use --reset or --uninstall, not both")
			}
			return app.runApps(cmd.Context(), runOptions{t: t, listen: listen, yes: yes, reset: reset, uninstall: uninstall, start: start})
		},
	}
	t.flags(cmd)
	cmd.Flags().IntVar(&listen, "listen", buttons.DefaultPort, "TCP port for the clock's button callbacks")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask before restarting the clock")
	cmd.Flags().BoolVar(&reset, "reset", false, "restore a clock left blocked by a crashed run")
	cmd.Flags().BoolVar(&emulated, "emulator", false, "run the apps in the browser emulator instead of on a clock")
	cmd.Flags().BoolVar(&uninstall, "uninstall", false, "remove pixie's button callback from the clock")
	return cmd
}

type runOptions struct {
	t                     target
	listen                int
	yes, reset, uninstall bool
	start                 string
}

func appIDs(all []appkit.Info) string {
	s := ""
	for i, a := range all {
		if i > 0 {
			s += ", "
		}
		s += a.ID
	}
	return s
}

func (a *App) runApps(ctx context.Context, o runOptions) error {
	r := a.resolver()
	f, err := r.Resolve(ctx, o.t.request(""))
	if err != nil {
		return err
	}
	c, ok := f.Clock.(*awtrixhttp.Clock)
	host, hok := f.Clock.(port.RunHost)
	if !ok || !hok {
		return needs("run", f.Info, errors.New("not AWTRIX 3"))
	}
	token, err := a.clockToken(f.Info)
	if err != nil {
		return err
	}
	runID, err := buttons.NewToken()
	if err != nil {
		return err
	}
	hostname, _ := os.Hostname()
	sess := &runs.Session{
		Host: host, Guard: a.guard(), Time: a.Time, Log: a.log(),
		RunID: runID, Owner: hostname + ":" + strconv.Itoa(os.Getpid()),
		Yes: o.yes, Confirm: a.confirm,
		FirewallHint: firewallHint(o.listen),
		// Ctrl+C during the undo of a failed start stops it (a reboot wait
		// can otherwise hang forever if the clock does not come back).
		CleanupCtx: func(ctx context.Context) (context.Context, context.CancelFunc) {
			a.printf("Restoring the clock (Ctrl+C to skip)…\n")
			return signal.NotifyContext(context.WithoutCancel(ctx), os.Interrupt, syscall.SIGTERM)
		},
	}
	switch {
	case o.reset:
		return sess.Reset(ctx)
	case o.uninstall:
		return sess.Uninstall(ctx)
	}

	clockIP := hostOnly(f.Info.Host)
	local, err := buttons.LocalIP(f.Info.Host)
	if err != nil {
		return err
	}
	l, err := buttons.Listen(net.JoinHostPort(local.String(), strconv.Itoa(o.listen)), token, clockIP, a.log())
	if err != nil {
		return err
	}
	defer l.Close()
	var moved atomic.Value // the clock's latest host, if the sender found it elsewhere
	sender := c.NewSender(awtrixhttp.SenderOptions{
		Time: a.Time, Log: a.log(),
		Resolve: func(ctx context.Context) (string, error) { return a.findAgain(ctx, f.Info) },
		OnHost: func(h string) {
			l.SetClock(hostOnly(h))
			moved.Store(h)
		},
	})
	defer sender.Stop()
	sess.Show = func(ctx context.Context, text string) error {
		req, err := awtrix.Notify(awtrix.Notification{Text: text, Stack: awtrix.Bool(false), Duration: awtrix.Int(15), Wakeup: true})
		if err != nil {
			return err
		}
		_, err = sender.Do(ctx, req)
		return err
	}

	runCtx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	if err := sess.Start(runCtx, l); err != nil {
		return err
	}
	if err := r.Commit(f); err != nil {
		a.log().Logf(port.Warn, "warning: could not remember the clock: %v", err)
	}
	zone, zerr := tz.NewZone("clock", f.Info.Zone)
	if zerr != nil {
		zone, _ = a.Zones.Local()
	}
	a.printf("Running on %s. Quit on the Desktop or press Ctrl+C to stop.\n", f.Info.Host)
	loop := &runs.Loop{
		Apps: apps.Registry(), Display: sender, Input: l, Sound: sender, Sensors: sender,
		Config: a.Config, Rand: rand.Crypto{}, Time: a.Time, Zone: zone, Log: a.log(), Start: o.start,
	}
	loopErr := loop.Run(runCtx)
	stopSignals()
	sender.Stop()
	if h, ok := moved.Load().(string); ok {
		c.T.Base = "http://" + h // Restore must talk to where the clock is now
	}
	// A second Ctrl+C cancels the restore.
	restoreCtx, stopRestore := signal.NotifyContext(context.WithoutCancel(ctx), os.Interrupt, syscall.SIGTERM)
	defer stopRestore()
	a.printf("Restoring the clock…\n")
	rerr := sess.Restore(restoreCtx)
	if errors.Is(loopErr, context.Canceled) {
		loopErr = nil
	}
	if rerr == nil && loopErr == nil {
		a.printf("Done.\n")
	}
	return errors.Join(loopErr, rerr)
}

// clockToken returns the clock's callback token, making one the first time.
func (a *App) clockToken(info port.ClockInfo) (string, error) {
	cfg, err := a.Config.Load()
	if err != nil {
		return "", err
	}
	for _, rc := range cfg.Clocks {
		if rc.Token != "" && ((info.ID != "" && rc.ID == info.ID) || rc.Host == info.Host) {
			return rc.Token, nil
		}
	}
	tok, err := buttons.NewToken()
	if err != nil {
		return "", err
	}
	err = a.Config.Update(func(c *port.Config) error {
		for i := range c.Clocks {
			if (info.ID != "" && c.Clocks[i].ID == info.ID) || c.Clocks[i].Host == info.Host {
				c.Clocks[i].Token = tok
				return nil
			}
		}
		c.Clocks = append(c.Clocks, port.RememberedClock{ID: info.ID, Name: info.Name, Host: info.Host, Kind: info.Kind, Token: tok})
		return nil
	})
	return tok, err
}

// findAgain looks for the clock (by its uid) on the network.
func (a *App) findAgain(ctx context.Context, info port.ClockInfo) (string, error) {
	all, err := a.resolver().Discover(ctx)
	if err != nil {
		return "", err
	}
	for _, f := range all {
		if f.Info.ID != "" && f.Info.ID == info.ID {
			return f.Info.Host, nil
		}
	}
	return "", errors.New("clock not found")
}

// confirm asks a yes/no question; without a terminal it fails.
func (a *App) confirm(q string) (bool, error) {
	if !a.Interactive {
		return false, fmt.Errorf("pixie must ask %q but has no terminal; use --yes", q)
	}
	ans, err := a.ask(q + " [y/N] ")
	if err != nil {
		return false, err
	}
	return ans == "y" || ans == "Y" || ans == "yes", nil
}

func hostOnly(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

func firewallHint(p int) string {
	return fmt.Sprintf("Check that your firewall lets the clock reach TCP port %d, e.g.\n"+
		"  sudo firewall-cmd --add-port=%d/tcp      (firewalld)\n"+
		"  sudo ufw allow %d/tcp                    (ufw)", p, p, p)
}

// runEmulated runs the apps in the browser emulator until Quit or Ctrl+C.
func (a *App) runEmulated(ctx context.Context, start string) error {
	zone, err := a.Zones.Local()
	if err != nil {
		return err
	}
	return a.emulate(ctx, "pixie run", "", false, func(ctx context.Context, e *emulator.Emulator) error {
		loop := &runs.Loop{
			Apps: apps.Registry(), Display: e, Input: e, Sound: e, Sensors: e,
			Config: a.Config, Rand: rand.Crypto{}, Time: a.Time, Zone: zone, Log: a.log(), Start: start,
		}
		err := loop.Run(ctx)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	})
}
