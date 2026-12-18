package cli

import (
	"context"

	"fmt"
	"github.com/connorcarpenter/pixie/internal/adapter/emulator"
	"github.com/connorcarpenter/pixie/internal/usecase/preview"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/usecase/icons"
)

// iconsCmd returns the icons command group.
func iconsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "icons",
		Short: "List and show the icons for --icon",
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List the built-in and your own icons",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			all, err := app.registry().List()
			if err != nil {
				return err
			}
			for _, ic := range all {
				frames := ""
				if n := len(ic.Sprite.Frames); n > 1 {
					frames = fmt.Sprintf(", %d frames", n)
				}
				app.printf("%-16s %dx%d%s (%s)\n", ic.Name, ic.Sprite.W, ic.Sprite.H, frames, ic.Source)
			}
			if app.Files != nil {
				app.printf("\nAdd your own as .pix or .gif files in %s\n", app.Files.IconDir())
			}
			return nil
		},
	}
	var browser bool
	show := &cobra.Command{
		Use:   "show <name|path>",
		Short: "Print the first frame of an icon as text, or play it in the browser",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ic, err := app.registry().Find(args[0])
			if err != nil {
				return err
			}
			if browser {
				return app.emulate(cmd.Context(), ic.Name, "", true, func(_ context.Context, e *emulator.Emulator) error {
					return e.PlayAnim(preview.Sprite(ic.Sprite))
				})
			}
			app.printf("%s", icons.Art(ic.Sprite))
			return nil
		},
	}
	show.Flags().BoolVar(&browser, "preview", false, "play the icon in the browser emulator")
	cmd.AddCommand(list, show)
	return cmd
}
