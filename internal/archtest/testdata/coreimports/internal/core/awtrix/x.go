package awtrix

import (
	"embed"
	"os"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/spf13/cobra"
)

var _ embed.FS
var _ = os.Exit
var _ cobra.Command
var _ port.Time
