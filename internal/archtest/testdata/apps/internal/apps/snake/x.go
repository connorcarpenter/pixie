package snake

import (
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/apps/common"
)

var _ frame.Frame
var _ = tz.X
var _ = common.X

func f(c chan int) {
	go f(c)
	select {}
}
