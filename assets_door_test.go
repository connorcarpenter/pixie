package pixie

import (
	"testing"

	"github.com/connorcarpenter/pixie/internal/apps/desktop"
)

// The Desktop compiles its Quit icon in (apps cannot embed files); it
// must match the built-in icon file users can see with "pixie icons".
func TestDoorIconMatchesDesktop(t *testing.T) {
	icons, err := IconFiles()
	if err != nil {
		t.Fatal(err)
	}
	if string(icons["door.pix"]) != desktop.DoorPix {
		t.Errorf("assets/icons/door.pix differs from desktop.DoorPix (keys %v)", keys(icons))
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
