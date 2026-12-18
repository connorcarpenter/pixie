package apps

import (
	"testing"

	"github.com/connorcarpenter/pixie/internal/apps/desktop"
)

func TestRegistry(t *testing.T) {
	all := Registry().All()
	var ids []string
	for _, in := range all {
		ids = append(ids, in.ID)
	}
	if len(ids) != 3 || ids[0] != desktop.ID {
		t.Errorf("ids %v", ids)
	}
}
