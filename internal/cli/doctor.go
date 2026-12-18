package cli

import (
	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie/internal/usecase/doctor"
)

// doctorCmd returns the doctor command, which checks (and with --fix repairs) this computer.
func doctorCmd(app *App) *cobra.Command {
	var (
		fix  bool
		host string
	)
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check that this computer can flash and reach the clock",
		Long: "doctor checks esptool, the dialout group, the USB connection, and the\n" +
			"clock on the network. --fix installs esptool (with uv or pipx) and adds\n" +
			"you to the dialout group (with sudo).",
		Example: "  pixie doctor\n  pixie doctor --fix",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env := doctor.Env{Sys: app.Sys, Flasher: app.Flasher, Clocks: app.resolver(), Host: host}
			return doctor.Report(app.printf, doctor.Run(cmd.Context(), env, fix))
		},
	}
	cmd.Flags().BoolVar(&fix, "fix", false, "repair the problems that pixie can repair")
	cmd.Flags().StringVar(&host, "ip", "", "address of the clock (default: search the local network)")
	return cmd
}
