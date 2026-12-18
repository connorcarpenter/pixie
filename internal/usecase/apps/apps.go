// Package apps lists and stops the custom apps on an AWTRIX 3 clock.
package apps

import (
	"context"
	"fmt"
	"slices"

	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/common"
)

// List returns the custom apps in rotation.
func List(ctx context.Context, c port.Clock) ([]port.AppInfo, error) {
	h, err := common.NeedAppHost(c)
	if err != nil {
		return nil, err
	}
	return h.ListApps(ctx)
}

// Stop removes the app. Without force it refuses apps that pixie did not
// make, so other tools' apps are not removed by a typo.
func Stop(ctx context.Context, c port.Clock, name string, force bool) error {
	if err := awtrix.ValidAppName(name); err != nil {
		return err
	}
	h, err := common.NeedAppHost(c)
	if err != nil {
		return err
	}
	if !force {
		list, err := h.ListApps(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(list, func(a port.AppInfo) bool { return a.Name == name })
		if i >= 0 && !list[i].Pixie {
			return fmt.Errorf("app %s was not made by pixie; give --force to remove it anyway", name)
		}
	}
	return h.StopApp(ctx, name)
}
