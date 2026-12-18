package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/device"
	"github.com/connorcarpenter/pixie/internal/scene"
)

// MessageApp is the AWTRIX 3 custom app that shows the message text.
const MessageApp = "message"

// messageCmd returns the message command, which scrolls text on the clock.
func messageCmd(app *App) *cobra.Command {
	var (
		host    string
		color   string
		effect  string
		overlay string
		speed   int
		icon    string
		rainbow bool
		only    bool
		keep    bool
	)
	cmd := &cobra.Command{
		Use:   "message <text>",
		Short: "Scroll a message on the clock (AWTRIX 3 only)",
		Long: "message saves a custom app that scrolls the text. The app stays after a\n" +
			"power cycle. By default it joins the app rotation; --only makes it the only app.\n\n" +
			"--icon shows an 8x8 icon before the text: \"heart\" for a built-in beating\n" +
			"heart, or the path of an 8x8 GIF.\n\n" +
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
			info, err := app.chooseClock(ctx, host, "")
			if err != nil {
				return err
			}
			if info.Kind != device.KindAwtrix {
				return fmt.Errorf("message needs AWTRIX 3, but the clock at %s runs %s firmware; run: pixie flash --awtrix3", info.Host, info.Kind)
			}
			fields := map[string]any{
				"text":        args[0],
				"pushIcon":    0,
				"repeat":      2,
				"scrollSpeed": speed,
			}
			if keep {
				fields["textCase"] = 2
			}
			if rainbow && color != "" {
				return fmt.Errorf("give --rainbow or --color, not both")
			}
			if color != "" {
				fields["color"] = color
			}
			if rainbow {
				fields["rainbow"] = true
			}
			if effect != "" {
				fields["effect"] = effect
			}
			if overlay != "" {
				fields["overlay"] = overlay
			}
			iconData, err := loadIcon(icon)
			if err != nil {
				return err
			}
			app.printf("Saving the message on %s and restarting the clock...\n", info.Host)
			if err := device.NewAwtrix(info.Host).ShowCustom(ctx, MessageApp, fields, iconData, only); err != nil {
				return err
			}
			app.printf("The clock shows %q now.\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&host, "ip", "", "address of the clock (default: search the local network)")
	cmd.Flags().StringVar(&color, "color", "", "text color, for example #FF69B4 (default: the clock's text color)")
	cmd.Flags().StringVar(&effect, "effect", "", "background effect, for example TwinklingStars")
	cmd.Flags().StringVar(&overlay, "overlay", "", "weather overlay, for example snow")
	cmd.Flags().IntVar(&speed, "speed", 80, "scroll speed in percent of the normal speed")
	cmd.Flags().StringVar(&icon, "icon", "", "icon before the text: heart, or the path of an 8x8 GIF")
	cmd.Flags().BoolVar(&rainbow, "rainbow", false, "fade each letter through the rainbow")
	cmd.Flags().BoolVar(&only, "only", false, "make the message the only app, with no app rotation")
	cmd.Flags().BoolVar(&keep, "keep-case", true, "show lowercase letters as typed instead of uppercase")
	cmd.AddCommand(messageStopCmd(app))
	return cmd
}

// messageStopCmd returns the message stop command, which removes the message app.
func messageStopCmd(app *App) *cobra.Command {
	var host string
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Remove the message from the clock and turn the built-in apps and app rotation on again",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			info, err := app.chooseClock(ctx, host, device.KindAwtrix)
			if err != nil {
				return err
			}
			if err := device.NewAwtrix(info.Host).StopApp(ctx, MessageApp); err != nil {
				return err
			}
			app.printf("Removed the message from the clock at %s.\n", info.Host)
			return nil
		},
	}
	cmd.Flags().StringVar(&host, "ip", "", "address of the clock (default: search the local network)")
	return cmd
}

// loadIcon returns the icon GIF for --icon: nil for none, the built-in beating
// heart for "heart", or else the contents of the file at that path.
func loadIcon(icon string) ([]byte, error) {
	switch icon {
	case "":
		return nil, nil
	case "heart":
		return scene.HeartIcon()
	}
	data, err := os.ReadFile(icon)
	if err != nil {
		return nil, fmt.Errorf("--icon: give heart or the path of an 8x8 GIF: %w", err)
	}
	return data, nil
}
