// Package apps assembles pixie's built-in apps, Desktop first.
package apps

import (
	"github.com/connorcarpenter/pixie/internal/apps/clockface"
	"github.com/connorcarpenter/pixie/internal/apps/desktop"
	"github.com/connorcarpenter/pixie/internal/apps/snake"
	"github.com/connorcarpenter/pixie/internal/core/appkit"
)

// Registry returns the built-in apps: the Desktop, then the apps it lists.
func Registry() *appkit.Registry {
	listed := []appkit.Info{snake.Info, clockface.Info}
	r, err := appkit.NewRegistry(append([]appkit.Info{desktop.Info(listed)}, listed...)...)
	if err != nil {
		panic(err) // the built-in list is fixed; its test catches this
	}
	return r
}
