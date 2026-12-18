package awtrixtest

import (
	"net/http"

	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp"
	"github.com/connorcarpenter/pixie/internal/port"
)

var _ http.Handler
var _ = awtrixhttp.New
var _ port.Time
