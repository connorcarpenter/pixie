package awtrix

import (
	"embed"
	"os"

	"github.com/spf13/cobra"
	"github.com/connorcarpenter/pixie/internal/port"
)

var _ embed.FS
var _ = os.Exit
var _ cobra.Command
var _ port.Time
