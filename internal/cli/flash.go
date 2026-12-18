package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/connorcarpenter/pixie"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/flash"
)

// flashCmd returns the flash command, which writes the stock or AWTRIX 3 firmware over USB.
func flashCmd(app *App) *cobra.Command {
	var (
		awtrix bool
		p      string
		baud   int
		yes    bool
		stub   bool
	)
	cmd := &cobra.Command{
		Use:   "flash",
		Short: "Write the original firmware (or AWTRIX 3) to the clock over USB",
		Long: "flash writes firmware over USB with esptool, with the ESP32 ROM loader\n" +
			"(esptool --no-stub). If the flash chip does not answer, it restarts the clock\n" +
			"and tries again, up to 10 times.\n\n" +
			"Without flags it writes the stock Ulanzi firmware " + pixie.StockVersion + " (without Wi-Fi settings).\n" +
			"With --awtrix3 it writes AWTRIX 3 " + pixie.AwtrixVersion + ".",
		Example: "  pixie flash\n  pixie flash --awtrix3",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := flash.Check(app.Sys); err != nil {
				return err
			}
			p, err := flash.Port(app.Flasher, p)
			if err != nil {
				return err
			}
			name, parts, next := "stock Ulanzi "+pixie.StockVersion, app.StockParts(), "pixie setup"
			if awtrix {
				name, parts, next = "AWTRIX 3 "+pixie.AwtrixVersion, app.AwtrixParts(), "pixie setup --awtrix3"
			}
			app.printf("WARNING: This replaces the firmware and erases the settings of the clock at %s.\n", p)
			app.printf("It writes the %s firmware. The buzzer sounds during the write. This takes a few minutes.\n", name)
			if !yes {
				answer, err := app.ask("Type yes to continue: ")
				if err != nil {
					return err
				}
				if answer != "yes" {
					return errors.New("flash canceled")
				}
			}
			if err := flash.Write(cmd.Context(), app.Flasher, p, parts, port.FlashOptions{Baud: baud, Stub: stub}); err != nil {
				return err
			}
			app.printf("\nThe clock has the %s firmware now.\nNext step: %s\n", name, next)
			return nil
		},
	}
	cmd.Flags().BoolVar(&awtrix, "awtrix3", false, "write AWTRIX 3 instead of the stock firmware")
	cmd.Flags().StringVar(&p, "port", "", "serial port of the clock (default: find the CH340 port)")
	cmd.Flags().IntVar(&baud, "baud", 115200, "serial speed for esptool")
	cmd.Flags().BoolVar(&stub, "stub", false, "use the faster esptool stub loader (it cannot reach the flash chip on some TC001 clocks)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
