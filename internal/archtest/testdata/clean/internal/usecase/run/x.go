package run

import (
	"context"
	"log/slog"

	"github.com/connorcarpenter/pixie/internal/apps/snake"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/common"
)

var _ context.Context
var _ *slog.Logger
var _ = snake.New
var _ port.Time
var _ = common.X
