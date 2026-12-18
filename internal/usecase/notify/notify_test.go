package notify

import (
	"context"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

func TestSendChecksFlags(t *testing.T) {
	bad := []port.NoteSpec{
		{Text: "x", Style: port.Style{Rainbow: true, Color: "#FF0000"}},
		{Text: "x", RTTTL: "a:d=4,o=5,b=100:c", Sound: "beep"},
		{Text: "x", Hold: true, Duration: 5},
		{Text: "x", Duration: -1},
		{Text: "x", RTTTL: "not a song"},
	}
	for _, n := range bad {
		c := &porttest.Clock{}
		if err := Send(context.Background(), c, n); err == nil || len(c.Notes) != 0 {
			t.Errorf("%+v accepted", n)
		}
	}
}

func TestSendShowsNotification(t *testing.T) {
	c := &porttest.Clock{}
	n := port.NoteSpec{Text: "Dinner!", RTTTL: "d:d=8,o=5,b=180:c,e,g", Duration: 5}
	if err := Send(context.Background(), c, n); err != nil || len(c.Notes) != 1 || c.Notes[0].Text != "Dinner!" {
		t.Errorf("err=%v notes=%v", err, c.Notes)
	}
	if err := Send(context.Background(), porttest.StockClock{C: c}, n); err == nil {
		t.Error("stock clock notified")
	}
}
