package cli

import (
	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
	"github.com/connorcarpenter/pixie/internal/usecase/doctor"
	"github.com/connorcarpenter/pixie/internal/usecase/health"
)

// deviceCmd returns the device command group, with commands that read the clock on the network.
func deviceCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "device",
		Short: "Read the state of the clock on the network",
	}
	var (
		t    target
		zone string
	)
	healthCmd := &cobra.Command{
		Use:   "health",
		Short: "Check the clock: firmware, Wi-Fi, battery, and time settings",
		Long: "device health reads the clock over the network and changes nothing.\n" +
			"pixie doctor checks this computer; device health checks the clock.\n\n" +
			"It fails if the clock shows the wrong time: a wrong time zone, no time\n" +
			"server, or (stock firmware) a time service that does not answer.",
		Example: "  pixie device health\n  pixie device health --ip 192.168.0.103",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			z, err := app.Zones.Lookup(zone)
			if err != nil {
				return err
			}
			return app.withClock(ctx, t, "", readOnly, func(f clocks.Found) error {
				results, err := health.Check(ctx, f.Clock, z, app.Time.Now(), app.TimeAPI)
				if err != nil {
					return err
				}
				return doctor.Report(app.printf, results)
			})
		},
	}
	t.flags(healthCmd)
	healthCmd.Flags().StringVar(&zone, "tz", "", "expected IANA time zone (default: the zone of this computer)")
	cmd.AddCommand(healthCmd)
	return cmd
}
