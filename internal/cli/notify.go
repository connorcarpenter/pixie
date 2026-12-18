package cli

import (
	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
	"github.com/connorcarpenter/pixie/internal/usecase/notify"
)

// notifyCmd returns the notify command, which shows a one-off notification.
func notifyCmd(app *App) *cobra.Command {
	var (
		t        target
		color    string
		rainbow  bool
		icon     string
		song     string
		sound    string
		hold     bool
		duration int
		effect   string
	)
	cmd := &cobra.Command{
		Use:   "notify <text>",
		Short: "Show a one-off notification on the clock (AWTRIX 3 only)",
		Long: "notify shows the text once over whatever the clock shows, then the clock\n" +
			"goes back to its apps. Nothing is saved on the clock, except the icon.\n\n" +
			"--rtttl plays a melody in RTTTL format with the buzzer; --sound plays a\n" +
			"melody saved on the clock. --hold keeps the notification until you press\n" +
			"the middle button.",
		Example: "  pixie notify \"Dinner is ready\" --icon heart\n" +
			"  pixie notify \"Door\" --rtttl \"bell:d=8,o=6,b=180:c,e,g\" --hold",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			iconData, err := app.registry().GIF(icon)
			if err != nil {
				return err
			}
			n := port.NoteSpec{
				Text:     args[0],
				Style:    port.Style{Color: color, Rainbow: rainbow, Effect: effect, KeepCase: true},
				Icon:     iconData,
				RTTTL:    song,
				Sound:    sound,
				Hold:     hold,
				Duration: duration,
			}
			return app.withClock(ctx, t, "", changes, func(f clocks.Found) error {
				if err := needs("notify", f.Info, notify.Send(ctx, f.Clock, n)); err != nil {
					return err
				}
				app.printf("Sent the notification to %s.\n", f.Info.Host)
				return nil
			})
		},
	}
	t.flags(cmd)
	cmd.Flags().StringVar(&color, "color", "", "text color, for example #FF69B4")
	cmd.Flags().BoolVar(&rainbow, "rainbow", false, "fade each letter through the rainbow")
	cmd.Flags().StringVar(&icon, "icon", "", "icon before the text: an icon name (pixie icons list), or the path of an 8x8 .gif or .pix")
	cmd.Flags().StringVar(&song, "rtttl", "", "melody to play, in RTTTL format")
	cmd.Flags().StringVar(&sound, "sound", "", "name of a melody saved on the clock")
	cmd.Flags().BoolVar(&hold, "hold", false, "keep the notification until the middle button is pressed")
	cmd.Flags().IntVar(&duration, "duration", 0, "seconds to show the notification (default: the clock's)")
	cmd.Flags().StringVar(&effect, "effect", "", "background effect, for example Fireworks")
	return cmd
}
