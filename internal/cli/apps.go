package cli

import (
	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/apps"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
)

// appsCmd returns the apps command group: the custom apps on the clock.
func appsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apps",
		Short: "List or remove the custom apps on the clock (AWTRIX 3 only)",
	}
	var lt target
	list := &cobra.Command{
		Use:   "list",
		Short: "List the custom apps in rotation",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return app.withClock(ctx, lt, port.KindAwtrix, readOnly, func(f clocks.Found) error {
				list, err := apps.List(ctx, f.Clock)
				if err != nil {
					return err
				}
				if len(list) == 0 {
					app.printf("No custom apps on the clock at %s.\n", f.Info.Host)
					return nil
				}
				for _, a := range list {
					var notes []string
					if a.Pixie {
						notes = append(notes, "pixie")
					}
					if a.Only {
						notes = append(notes, "only app")
					}
					app.printf("%-16s %s\n", a.Name, joinNotes(notes))
				}
				return nil
			})
		},
	}
	lt.flags(list)

	var (
		st    target
		force bool
	)
	stop := &cobra.Command{
		Use:   "stop <name>",
		Short: "Remove a custom app; if it was the only app, turn rotation on again",
		Example: "  pixie apps stop message\n" +
			"  pixie apps stop weather --force",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			return app.withClock(ctx, st, port.KindAwtrix, changes, func(f clocks.Found) error {
				if err := apps.Stop(ctx, f.Clock, args[0], force); err != nil {
					return err
				}
				app.printf("Removed %s from the clock at %s.\n", args[0], f.Info.Host)
				return nil
			})
		},
	}
	st.flags(stop)
	stop.Flags().BoolVar(&force, "force", false, "remove an app that pixie did not make")
	cmd.AddCommand(list, stop)
	return cmd
}

func joinNotes(notes []string) string {
	if len(notes) == 0 {
		return ""
	}
	s := "(" + notes[0]
	for _, n := range notes[1:] {
		s += ", " + n
	}
	return s + ")"
}
