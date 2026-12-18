package porttest

import (
	"net/http"
	"sync"

	"github.com/connorcarpenter/pixie/internal/adapter/sys"
	"github.com/connorcarpenter/pixie/internal/port"
)

var _ sync.Mutex
var _ http.Handler
var _ port.Clock
var _ = sys.X
