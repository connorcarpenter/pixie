// Package notify shows one-off notifications on an AWTRIX 3 clock (spec §5.8).
package notify

import (
	"context"
	"errors"
	"fmt"

	"github.com/connorcarpenter/pixie/internal/core/rtttl"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/common"
)

// Send checks the notification and shows it.
func Send(ctx context.Context, c port.Clock, n port.NoteSpec) error {
	if n.Style.Rainbow && n.Style.Color != "" {
		return errors.New("give --rainbow or --color, not both")
	}
	if n.RTTTL != "" && n.Sound != "" {
		return errors.New("give --rtttl or --sound, not both")
	}
	if n.Hold && n.Duration > 0 {
		return errors.New("give --hold or --duration, not both")
	}
	if n.Duration < 0 {
		return fmt.Errorf("--duration %d: give seconds above 0", n.Duration)
	}
	if n.RTTTL != "" {
		if _, err := rtttl.Parse(n.RTTTL); err != nil {
			return fmt.Errorf("--rtttl: %w", err)
		}
	}
	h, err := common.NeedAppHost(c)
	if err != nil {
		return err
	}
	return h.Notify(ctx, n)
}
