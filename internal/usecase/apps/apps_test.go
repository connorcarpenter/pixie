package apps

import (
	"context"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

func TestStopRefusesForeignAppsWithoutForce(t *testing.T) {
	c := &porttest.Clock{Apps: []port.AppInfo{{Name: "message", Pixie: true}, {Name: "weather"}}}
	ctx := context.Background()
	if err := Stop(ctx, c, "weather", false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("err = %v", err)
	}
	if err := Stop(ctx, c, "weather", true); err != nil {
		t.Error(err)
	}
	if err := Stop(ctx, c, "message", false); err != nil {
		t.Error(err)
	}
	if err := Stop(ctx, c, "gone", false); err != nil {
		t.Errorf("stopping an absent app: %v", err)
	}
	if err := Stop(ctx, c, "../x", true); err == nil {
		t.Error("bad name accepted")
	}
	if got := strings.Join(c.Calls, ","); !strings.Contains(got, "StopApp weather") || !strings.Contains(got, "StopApp message") {
		t.Errorf("calls = %v", c.Calls)
	}
}

func TestListNeedsAwtrix(t *testing.T) {
	if _, err := List(context.Background(), porttest.StockClock{C: &porttest.Clock{}}); err == nil {
		t.Error("stock clock listed apps")
	}
}
