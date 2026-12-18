package snake

import (
	"github.com/connorcarpenter/pixie/internal/apps/common"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/tz"
)

var _ frame.Frame
var _ = tz.X
var _ = common.X

func f(c chan int) {
	go f(c)
	select {}
}
