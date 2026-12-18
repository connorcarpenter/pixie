package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/connorcarpenter/pixie/internal/adapter/emulator"
)

// emulate starts the browser emulator, opens it, runs fn, and (if wait)
// keeps serving until Ctrl+C or ctx ends.
func (a *App) emulate(ctx context.Context, title, note string, wait bool, fn func(ctx context.Context, e *emulator.Emulator) error) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	e, err := emulator.Start(title, note)
	if err != nil {
		return err
	}
	defer e.Close()
	a.printf("Emulator at %s (press Ctrl+C to stop)\n", e.URL())
	if err := a.OpenBrowser(e.URL()); err != nil {
		a.printf("Open the address in your browser: %v\n", err)
	}
	if err := fn(ctx, e); err != nil {
		return err
	}
	if wait {
		<-ctx.Done()
	}
	return nil
}
