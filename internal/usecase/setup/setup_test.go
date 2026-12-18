package setup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
)

func TestWaitRetriesUntilTheClockAnswers(t *testing.T) {
	tm := porttest.NewTime(time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC))
	opener := porttest.Opener{}
	disc := &porttest.Discoverer{Replies: []string{"10.0.0.5"}}
	w := Waiter{Clocks: clocks.Resolver{Opener: opener, Disc: disc, Config: &porttest.Config{}}, Time: tm, Poll: time.Second, Timeout: time.Minute}
	done := make(chan error, 1)
	var f clocks.Found
	go func() {
		var err error
		f, err = w.Wait(context.Background(), clocks.Request{Want: port.KindAwtrix})
		done <- err
	}()
	for tm.Pending() == 0 {
		time.Sleep(time.Millisecond)
	}
	opener["10.0.0.5"] = &porttest.Clock{Info_: port.ClockInfo{Host: "10.0.0.5", Kind: port.KindAwtrix}}
	tm.Advance(time.Second)
	if err := <-done; err != nil || f.Info.Host != "10.0.0.5" {
		t.Fatalf("f = %+v, err = %v", f, err)
	}
}

func TestWaitGivesUpAfterTheTimeoutWithTheLastError(t *testing.T) {
	tm := porttest.NewTime(time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC))
	w := Waiter{Clocks: clocks.Resolver{Opener: porttest.Opener{}, Disc: &porttest.Discoverer{}, Config: &porttest.Config{}}, Time: tm, Poll: 10 * time.Second, Timeout: 25 * time.Second}
	done := make(chan error, 1)
	go func() { _, err := w.Wait(context.Background(), clocks.Request{}); done <- err }()
	for range 2 {
		for tm.Pending() == 0 {
			time.Sleep(time.Millisecond)
		}
		tm.Advance(10 * time.Second)
	}
	err := <-done
	if err == nil || !strings.Contains(err.Error(), "clock not found: no clock found") {
		t.Fatalf("err = %v", err)
	}
}

func TestWaitStopsAtAChoiceError(t *testing.T) {
	two := porttest.Opener{
		"10.0.0.1": &porttest.Clock{Info_: port.ClockInfo{Host: "10.0.0.1", Kind: port.KindAwtrix, ID: "a"}},
		"10.0.0.2": &porttest.Clock{Info_: port.ClockInfo{Host: "10.0.0.2", Kind: port.KindAwtrix, ID: "b"}},
	}
	w := Waiter{Clocks: clocks.Resolver{Opener: two, Disc: &porttest.Discoverer{Replies: []string{"10.0.0.1", "10.0.0.2"}}, Config: &porttest.Config{}}, Time: porttest.NewTime(time.Time{})}
	if _, err := w.Wait(context.Background(), clocks.Request{}); !errors.Is(err, clocks.ErrNoChoice) {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigureSetsZoneThenFormat(t *testing.T) {
	c := &porttest.Clock{}
	z, _ := tz.NewZone("America/Denver", "MST7MDT,M3.2.0,M11.1.0")
	if err := Configure(context.Background(), c, z); err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Calls, ",") != "SetZone,SetFormat" || *c.Format != port.USFormat || c.Zone.Name != "America/Denver" {
		t.Errorf("calls %v format %+v", c.Calls, c.Format)
	}
}
