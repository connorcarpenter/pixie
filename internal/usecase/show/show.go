// Package show puts apps on the clock and takes them off: the message and
// demo commands.
package show

import (
	"context"

	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/common"
)

// App names of the commands.
const (
	DemoApp    = "pixie"
	MessageApp = "message"
)

// App shows a after checking it fits the clock's rules.
func App(ctx context.Context, c port.Clock, a port.AppSpec) error {
	if err := awtrix.ValidAppName(a.Name); err != nil {
		return err
	}
	h, err := common.NeedAppHost(c)
	if err != nil {
		return err
	}
	return h.ShowApp(ctx, a)
}

// Demo makes the GIF the only app.
func Demo(ctx context.Context, c port.Clock, gif []byte) error {
	return App(ctx, c, port.AppSpec{Name: DemoApp, Icon: gif, Only: true})
}

// Stop removes the app.
func Stop(ctx context.Context, c port.Clock, name string) error {
	h, err := common.NeedAppHost(c)
	if err != nil {
		return err
	}
	return h.StopApp(ctx, name)
}
