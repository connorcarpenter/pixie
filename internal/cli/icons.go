package cli

import (
	"fmt"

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
	show := &cobra.Command{
		Use:   "show <name|path>",
		Short: "Print the first frame of an icon as text",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ic, err := app.registry().Find(args[0])
			if err != nil {
				return err
			}
			app.printf("%s", icons.Art(ic.Sprite))
			return nil
		},
	}
	cmd.AddCommand(list, show)
	return cmd
}
