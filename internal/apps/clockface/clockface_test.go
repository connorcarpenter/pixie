package clockface

import (
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/font"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

func view(c *Face) *frame.Frame {
	var f frame.Frame
	c.View(&f)
	return &f
}

// textFrame draws s like the face does, to compare.
func textFrame(fnt *font.Font, s string, y int, c frame.Color) *frame.Frame {
	var f frame.Frame
	f.Text(fnt, s, (frame.W-fnt.Width(s))/2, y, c)
	return &f
}

func TestShowsTwelveHourTimeAndSeconds(t *testing.T) {
	c := Info.New(0, nil).(*Face)
	c.Init()
	if !strings.Contains(view(c).Art(nil), "#") {
		t.Error("blank before the first time")
	}
	c.Update(appkit.WallTime{Hour: 0, Minute: 5, Second: 30})
	f := view(c)
	if f.At(16, 7) != secColor || f.At(17, 7) != frame.Black {
		t.Errorf("seconds bar:\n%s", f.Art(nil))
	}
	c.Update(appkit.WallTime{Hour: 12, Minute: 5, Second: 30})
	if !f.Equal(view(c)) {
		t.Error("0:05 and 12:05 differ (both are 12:05)")
	}
	c.Update(appkit.WallTime{Hour: 13, Minute: 5, Second: 30})
	if f.Equal(view(c)) {
		t.Error("13:05 shows as 12:05")
	}
}

func TestSelectShowsSensorsFor3s(t *testing.T) {
	c := Info.New(0, nil).(*Face)
	c.Update(appkit.WallTime{Hour: 9, Minute: 41})
	tap := appkit.Input{Event: input.Event{Kind: input.Tap, Button: input.Select}}
	c.Update(tap)
	if !view(c).Equal(textFrame(font.Tiny, "WAIT", 1, tempColor)) {
		t.Errorf("no reads yet:\n%s", view(c).Art(nil))
	}
	c.Update(appkit.Sensors{Lux: 120, TempC: 21, Humidity: 45, HasTemp: true})
	if !view(c).Equal(textFrame(font.Tiny, "T21 H--", 1, tempColor)) {
		t.Errorf("temperature:\n%s", view(c).Art(nil))
	}
	for i := 0; i < 6; i++ {
		c.Update(appkit.Tick{N: i})
	}
	if !view(c).Equal(textFrame(font.Tiny, "LUX 120", 1, luxColor)) {
		t.Errorf("lux:\n%s", view(c).Art(nil))
	}
	for i := 6; i < 12; i++ {
		c.Update(appkit.Tick{N: i})
	}
	if view(c).At(0, 7) != secColor {
		t.Error("time not back after 3 s")
	}
}

func TestInfo(t *testing.T) {
	if Info.Deterministic || Info.Icon.W != 8 {
		t.Errorf("%+v", Info)
	}
}
