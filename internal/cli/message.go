package cli

import (
	"context"
	"fmt"

	"github.com/connorcarpenter/pixie/internal/adapter/emulator"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
	"github.com/connorcarpenter/pixie/internal/usecase/preview"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
	"github.com/connorcarpenter/pixie/internal/usecase/show"
)

// MessageApp is the AWTRIX 3 custom app that shows the message text.
const MessageApp = show.MessageApp

// messageCmd returns the message command, which scrolls text on the clock.
func messageCmd(app *App) *cobra.Command {
	var (
		t       target
		color   string
		effect  string
		overlay string
		speed   int
		icon    string
		rainbow bool
		only    bool
		keep    bool
		browser bool
	)
	cmd := &cobra.Command{
		Use:   "message <text>",
		Short: "Scroll a message on the clock (AWTRIX 3 only)",
		Long: "message saves a custom app that scrolls the text. The app stays after a\n" +
			"power cycle. By default it joins the app rotation; --only makes it the only app.\n\n" +
			"--icon shows an 8x8 icon before the text: the name of an icon (see\n" +
			"pixie icons list), or the path of an 8x8 .gif or .pix file.\n\n" +
			"Effects: Fade, MovingLine, PingPong, Radar, Checkerboard, Fireworks,\n" +
			"PlasmaCloud, Ripple, Snake, Pacifica, TheaterChase, Plasma, Matrix,\n" +
			"SwirlIn, SwirlOut, TwinklingStars, ColorWaves.\n" +
			"Overlays: snow, rain, drizzle, storm, thunder, frost.",
		Example: "  pixie message \"Back at 3pm\"\n" +
			"  pixie message \"I love you!\" --icon heart --rainbow\n" +
			"  pixie message \"Happy birthday!\" --icon cake.gif --effect Fireworks --only\n" +
			"  pixie message stop",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if rainbow && color != "" {
				return fmt.Errorf("give --rainbow or --color, not both")
			}
			if browser {
				var sp *sprite.Sprite
				if icon != "" {
					ic, err := app.registry().Find(icon)
					if err != nil {
						return err
					}
					sp = &ic.Sprite
				}
				anim := preview.Message(args[0], sp, color, rainbow)
				return app.emulate(ctx, args[0], preview.Note, true, func(_ context.Context, e *emulator.Emulator) error {
					return e.PlayAnim(anim)
				})
			}
			iconData, err := app.registry().GIF(icon)
			if err != nil {
				return err
			}
			spec := port.AppSpec{
				Name: MessageApp,
				Text: args[0],
				Style: port.Style{Color: color, Rainbow: rainbow, Effect: effect, Overlay: overlay,
					ScrollSpeed: speed, KeepCase: keep, Repeat: 2},
				Icon: iconData,
				Only: only,
			}
			return app.withClock(ctx, t, "", changes, func(f clocks.Found) error {
				app.printf("Saving the message on %s...\n", f.Info.Host)
				if err := needs("message", f.Info, show.App(ctx, f.Clock, spec)); err != nil {
					return err
				}
				app.printf("The clock shows %q now.\n", args[0])
				return nil
			})
		},
	}
	t.flags(cmd)
	cmd.Flags().StringVar(&color, "color", "", "text color, for example #FF69B4 (default: the clock's text color)")
	cmd.Flags().StringVar(&effect, "effect", "", "background effect, for example TwinklingStars")
	cmd.Flags().StringVar(&overlay, "overlay", "", "weather overlay, for example snow")
	cmd.Flags().IntVar(&speed, "speed", 80, "scroll speed in percent of the normal speed")
	cmd.Flags().StringVar(&icon, "icon", "", "icon before the text: an icon name (pixie icons list), or the path of an 8x8 .gif or .pix")
	cmd.Flags().BoolVar(&rainbow, "rainbow", false, "fade each letter through the rainbow")
	cmd.Flags().BoolVar(&only, "only", false, "make the message the only app, with no app rotation")
	cmd.Flags().BoolVar(&browser, "preview", false, "show an approximation in the browser emulator instead of on the clock")
	cmd.Flags().BoolVar(&keep, "keep-case", true, "show lowercase letters as typed instead of uppercase")
	cmd.AddCommand(messageStopCmd(app))
	return cmd
}

// messageStopCmd returns the message stop command, which removes the message app.
func messageStopCmd(app *App) *cobra.Command {
	var t target
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Remove the message from the clock and turn the built-in apps and app rotation on again",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return app.withClock(ctx, t, port.KindAwtrix, changes, func(f clocks.Found) error {
				if err := show.Stop(ctx, f.Clock, MessageApp); err != nil {
					return err
				}
				app.printf("Removed the message from the clock at %s.\n", f.Info.Host)
				return nil
			})
		},
	}
	t.flags(cmd)
	return cmd
}
