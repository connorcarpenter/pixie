package show

import (
	"context"
	"errors"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
	"github.com/connorcarpenter/pixie/internal/usecase/common"
)

func TestDemoIsTheOnlyAppWithTheGIFAsIcon(t *testing.T) {
	c := &porttest.Clock{}
	if err := Demo(context.Background(), c, []byte("GIF89a")); err != nil {
		t.Fatal(err)
	}
	a := c.Shown[DemoApp]
	if !a.Only || string(a.Icon) != "GIF89a" || a.Text != "" {
		t.Errorf("shown = %+v", a)
	}
}

func TestStockClockAndBadNamesAreRefused(t *testing.T) {
	s := porttest.StockClock{C: &porttest.Clock{}}
	if err := App(context.Background(), s, port.AppSpec{Name: MessageApp}); !errors.Is(err, common.ErrNeedsAwtrix) {
		t.Errorf("err = %v", err)
	}
	if err := Stop(context.Background(), s, MessageApp); !errors.Is(err, common.ErrNeedsAwtrix) {
		t.Errorf("err = %v", err)
	}
	c := &porttest.Clock{}
	if err := App(context.Background(), c, port.AppSpec{Name: "a b"}); err == nil || len(c.Calls) != 0 {
		t.Errorf("bad name: err %v, calls %v", err, c.Calls)
	}
	if err := Stop(context.Background(), c, MessageApp); err != nil || c.Calls[0] != "StopApp message" {
		t.Errorf("stop: err %v, calls %v", err, c.Calls)
	}
}
