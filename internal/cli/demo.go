package cli

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie"
	"github.com/connorcarpenter/pixie/internal/core/scene"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/preview"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
	"github.com/connorcarpenter/pixie/internal/usecase/show"
)

// AppName is the AWTRIX 3 custom app that shows the demo GIF.
const AppName = show.DemoApp

// demoCmd returns the demo command, which shows a GIF on the clock or in the browser emulator.
func demoCmd(app *App) *cobra.Command {
	var (
		name    string
		browser bool
		t       target
		introMS int
	)
	cmd := &cobra.Command{
		Use:   "demo <gif>",
		Short: "Show a GIF on the clock (AWTRIX 3 only), or in the browser emulator",
		Long: "demo makes the GIF the only app on the clock, with no app rotation.\n\n" +
			"--name puts a person's name in the text. GIFs that pixie made keep their\n" +
			"scene, so pixie renders them again with the name. Other GIFs get a\n" +
			"\"Merry Christmas <name>!\" line that scrolls before them.\n\n" +
			"--preview shows the result in the browser emulator and does not change the clock.",
		Example: "  pixie demo gifs/robot-coke.gif\n  pixie demo gifs/robot-coke.gif --name Katie --preview",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			if name != "" {
				s, saved, err := scene.Saved(data)
				if err != nil {
					return err
				}
				if saved {
					s.Name = name
					var art scene.Art
					if art, err = pixie.SceneArt(); err == nil {
						data, err = s.Encode(art)
					}
				} else {
					data, err = scene.WithIntro(data, "Merry Christmas "+name+"!", introMS)
				}
				if err != nil {
					return err
				}
			}
			if browser {
				page, err := preview.Decode(data, filepath.Base(args[0]))
				if err != nil {
					return err
				}
				return preview.Serve(ctx, page, func(url string) {
					app.printf("Preview at %s (press Ctrl+C to stop)\n", url)
					if err := app.OpenBrowser(url); err != nil {
						app.printf("Open the address in your browser: %v\n", err)
					}
				})
			}
			return app.withClock(ctx, t, "", changes, func(f clocks.Found) error {
				app.printf("Uploading %d bytes to %s...\n", len(data), f.Info.Host)
				if err := needs("demo", f.Info, show.Demo(ctx, f.Clock, data)); err != nil {
					return err
				}
				app.printf("The clock shows %s now, with no app rotation.\n", filepath.Base(args[0]))
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "person's name to put in the text")
	cmd.Flags().BoolVar(&browser, "preview", false, "show the GIF in the browser emulator instead of on the clock")
	t.flags(cmd)
	cmd.Flags().IntVar(&introMS, "intro-delay", 60, "frame delay in ms of the name line for GIFs that pixie did not make")
	cmd.AddCommand(demoStopCmd(app))
	return cmd
}

// demoStopCmd returns the demo stop command, which removes the demo app and turns app rotation on again.
func demoStopCmd(app *App) *cobra.Command {
	var t target
	cmd := &cobra.Command{
		Use:     "stop",
		Short:   "Remove the demo from the clock and turn the built-in apps and app rotation on again",
		Example: "  pixie demo stop\n  pixie demo stop --ip 192.168.0.103",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return app.withClock(ctx, t, port.KindAwtrix, changes, func(f clocks.Found) error {
				if err := show.Stop(ctx, f.Clock, AppName); err != nil {
					return err
				}
				app.printf("Removed the demo from the clock at %s. The built-in apps are on, and the clock rotates its apps again.\n", f.Info.Host)
				return nil
			})
		},
	}
	t.flags(cmd)
	return cmd
}
