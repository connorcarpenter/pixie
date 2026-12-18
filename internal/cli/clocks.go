package cli

import (
	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
)

// clocksCmd returns the clocks command group: the remembered clocks.
func clocksCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "clocks",
		Short: "List, forget or rename the clocks pixie remembers",
		Long: "pixie remembers each clock it finds on the network, and uses the last one\n" +
			"by default. --clock <name> picks another; --ip skips the remembered clocks.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := app.Config.Load()
			if err != nil {
				return err
			}
			if len(cfg.Clocks) == 0 {
				app.printf("No remembered clocks. Commands remember the clock they find on the network.\n")
				return nil
			}
			for _, c := range cfg.Clocks {
				mark := " "
				if c.Name == cfg.Default {
					mark = "*"
				}
				app.printf("%s %-20s %-8s %s\n", mark, c.Name, c.Kind, c.Host)
			}
			return nil
		},
	}
	forget := &cobra.Command{
		Use:   "forget <name>",
		Short: "Forget a remembered clock",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := clocks.Forget(app.Config, args[0]); err != nil {
				return err
			}
			app.printf("Forgot %s.\n", args[0])
			return nil
		},
	}
	rename := &cobra.Command{
		Use:   "rename <old> <new>",
		Short: "Rename a remembered clock",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := clocks.Rename(app.Config, args[0], args[1]); err != nil {
				return err
			}
			app.printf("Renamed %s to %s.\n", args[0], args[1])
			return nil
		},
	}
	cmd.AddCommand(forget, rename)
	return cmd
}
