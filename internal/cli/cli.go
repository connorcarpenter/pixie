// Package cli defines the pixie commands: flags, prompts, output and the
// wiring of adapters into use cases. It is the composition root.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie"
	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/buttons"
	"github.com/connorcarpenter/pixie/internal/adapter/config"
	"github.com/connorcarpenter/pixie/internal/adapter/discovery"
	"github.com/connorcarpenter/pixie/internal/adapter/esptool"
	"github.com/connorcarpenter/pixie/internal/adapter/stockhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/sys"
	"github.com/connorcarpenter/pixie/internal/adapter/systime"
	"github.com/connorcarpenter/pixie/internal/adapter/timeapi"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
	"github.com/connorcarpenter/pixie/internal/usecase/icons"
	"github.com/connorcarpenter/pixie/internal/usecase/runguard"
)

// App holds the adapters the commands use, so tests can replace them.
type App struct {
	In          *bufio.Reader
	Out         io.Writer
	Interactive bool
	Verbose     bool

	Sys     port.SysProbe
	Flasher port.Flasher
	Opener  port.ClockOpener
	Disc    port.Discoverer
	Config  port.ConfigStore
	Zones   port.ZoneSource
	Time    port.Time
	TimeAPI port.TimeAPI
	Files   port.UserFiles
	Live    port.LiveCheck
	Icons   map[string][]byte // built-in .pix icons by file name

	OpenBrowser func(url string) error
	FindTimeout time.Duration
	StockParts  func() []port.Part
	AwtrixParts func() []port.Part
}

// SystemApp returns the App for the real computer.
func SystemApp() *App {
	app := &App{
		In:          bufio.NewReader(os.Stdin),
		Out:         os.Stdout,
		Interactive: isTerminal(os.Stdin),
		Sys:         sys.NewProbe(),
		Flasher:     esptool.NewFlasher(os.Stdout),
		Opener:      Opener(systime.Time{}, nil),
		Zones:       sys.SystemZones(),
		Time:        systime.Time{},
		TimeAPI:     timeapi.New(),
		Live:        buttons.NewLiveCheck(),
		OpenBrowser: func(url string) error { return exec.Command("xdg-open", url).Start() },
		FindTimeout: 5 * time.Minute,
		StockParts:  pixie.StockParts,
		AwtrixParts: pixie.AwtrixParts,
	}
	app.Disc = discovery.New(app.log())
	if dir, err := config.DefaultDir(); err == nil {
		app.Config = config.Store{Dir: dir}
		app.Files = config.Files{Dir: dir}
	} else {
		app.Config = memConfig{}
	}
	if icons, err := pixie.IconFiles(); err == nil {
		app.Icons = icons
	}
	return app
}

// ProbeTimeout is how long a host has to answer as a clock.
const ProbeTimeout = 3 * time.Second

// Opener returns the ClockOpener that asks a host for AWTRIX 3, then for
// the stock firmware. tune, if set, adjusts each AWTRIX client (tests
// shorten the reboot waits).
func Opener(t port.Time, tune func(*awtrixhttp.Clock)) port.ClockOpener {
	return port.OpenerFunc(func(ctx context.Context, target port.Target) (port.Clock, error) {
		a, aerr := awtrixhttp.Probe(ctx, target.Host, ProbeTimeout)
		if aerr == nil {
			if tune != nil {
				tune(a)
			}
			return a, nil
		}
		s, serr := stockhttp.Probe(ctx, target.Host, ProbeTimeout)
		if serr == nil {
			s.Now = t.Now
			return s, nil
		}
		if errors.Is(serr, stockhttp.ErrNotStock) {
			return nil, fmt.Errorf("%s: %w", target.Host, port.ErrNotClock)
		}
		return nil, aerr
	})
}

// memConfig is the config when there is no config directory: nothing is
// remembered.
type memConfig struct{}

func (memConfig) Load() (port.Config, error)            { return port.Config{}, nil }
func (memConfig) Update(func(*port.Config) error) error { return nil }

// NewRoot returns the pixie root command with all subcommands.
func NewRoot(app *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "pixie",
		Short: "Set up and program the Ulanzi TC001 pixel clock",
		Long: "pixie flashes the Ulanzi TC001 pixel clock over USB, walks you through its\n" +
			"Wi-Fi and time setup, and shows scrolling GIF scenes on it.",
		SilenceUsage: true,
	}
	root.PersistentFlags().BoolVarP(&app.Verbose, "verbose", "v", false, "print what pixie does on the network")
	root.AddCommand(flashCmd(app), setupCmd(app), demoCmd(app), messageCmd(app), notifyCmd(app),
		appsCmd(app), runCmd(app), clocksCmd(app), iconsCmd(app), doctorCmd(app), deviceCmd(app))
	return root
}

// printf writes formatted text to the app output.
func (a *App) printf(format string, args ...any) {
	fmt.Fprintf(a.Out, format, args...)
}

// ask prints a prompt and returns the next input line without the newline.
func (a *App) ask(prompt string) (string, error) {
	a.printf("%s", prompt)
	line, err := a.In.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", fmt.Errorf("read answer: %w", err)
	}
	return strings.TrimSpace(line), nil
}

// isTerminal reports whether f is a terminal, so pixie can ask questions.
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// appLog prints debug lines when --verbose is on.
type appLog struct{ a *App }

func (l appLog) Logf(level port.Level, format string, args ...any) {
	if level == port.Debug && !l.a.Verbose {
		return
	}
	l.a.printf(format+"\n", args...)
}

func (a *App) log() port.Log { return appLog{a} }

// resolver returns the clock resolver of the app.
func (a *App) resolver() clocks.Resolver {
	r := clocks.Resolver{Opener: a.Opener, Disc: a.Disc, Config: a.Config, Log: a.log()}
	if a.Interactive {
		r.Choose = a.chooseClock
	}
	return r
}

// chooseClock asks which of several clocks to use.
func (a *App) chooseClock(found []port.ClockInfo) (int, error) {
	a.printf("More than one clock found:\n")
	for i, c := range found {
		a.printf("  %d) %s\n", i+1, clocks.Describe(c))
	}
	for {
		answer, err := a.ask(fmt.Sprintf("Choose a clock [1-%d]: ", len(found)))
		if err != nil {
			return 0, err
		}
		var n int
		if _, err := fmt.Sscan(answer, &n); err == nil && n >= 1 && n <= len(found) {
			return n - 1, nil
		}
		a.printf("Type a number from 1 to %d.\n", len(found))
	}
}

// target is the --ip and --clock flags of a command.
type target struct{ host, clock string }

func (t *target) flags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&t.host, "ip", "", "address of the clock (default: the remembered clock, or search the local network)")
	cmd.Flags().StringVar(&t.clock, "clock", "", "name of a remembered clock")
}

func (t target) request(want port.Kind) clocks.Request {
	return clocks.Request{Host: t.host, Clock: t.clock, Want: want}
}

// Access says whether a command changes the clock.
type access bool

const (
	readOnly access = false
	changes  access = true
)

// withClock finds the clock, checks that no pixie run owns it if the
// command changes it, runs fn, and after fn succeeds remembers the clock
// as the default.
func (a *App) withClock(ctx context.Context, t target, want port.Kind, acc access, fn func(clocks.Found) error) error {
	r := a.resolver()
	f, err := r.Resolve(ctx, t.request(want))
	if err != nil {
		return err
	}
	if acc == changes {
		if err := a.guard().Check(ctx, f.Clock); err != nil {
			return err
		}
	}
	if err := fn(f); err != nil {
		return err
	}
	if err := r.Commit(f); err != nil {
		a.log().Logf(port.Warn, "warning: could not remember the clock: %v", err)
	}
	return nil
}

// needs names the clock and the fix when a command needs AWTRIX 3.
func needs(cmd string, info port.ClockInfo, err error) error {
	if err == nil || info.Kind == port.KindAwtrix {
		return err
	}
	return fmt.Errorf("%s needs AWTRIX 3, but the clock at %s runs %s firmware; run: pixie flash --awtrix3", cmd, info.Host, info.Kind)
}

// guard returns the run-file guard of the app.
func (a *App) guard() runguard.Guard {
	return runguard.Guard{Live: a.Live, Time: a.Time, Log: a.log()}
}

// registry returns the icon registry of the app.
func (a *App) registry() icons.Registry {
	return icons.Registry{Builtin: a.Icons, User: a.Files}
}
