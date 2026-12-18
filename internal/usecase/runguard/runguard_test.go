package runguard

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

type live struct {
	answers []bool
	asked   int
}

func (l *live) Alive(context.Context, string) bool {
	l.asked++
	if len(l.answers) == 0 {
		return false
	}
	a := l.answers[0]
	l.answers = l.answers[1:]
	return a
}

type hostClock struct {
	*porttest.Clock
	*porttest.RunHost
}

func clock(run *port.RunState) hostClock {
	return hostClock{&porttest.Clock{}, &porttest.RunHost{Run: run}}
}

func guard(l *live, tm *porttest.Time, log *porttest.Log) Guard {
	return Guard{Live: l, Time: tm, Log: log}
}

func TestNoRunFilePasses(t *testing.T) {
	l := &live{}
	if err := guard(l, porttest.NewTime(time.Unix(0, 0)), &porttest.Log{}).Check(context.Background(), clock(nil)); err != nil || l.asked != 0 {
		t.Errorf("err=%v asked=%d", err, l.asked)
	}
}

func TestStockClockPasses(t *testing.T) {
	if err := (Guard{}).Check(context.Background(), &porttest.Clock{}); err != nil {
		t.Error(err)
	}
}

func TestLiveRunRefusesNamingOwner(t *testing.T) {
	l := &live{answers: []bool{true}}
	err := guard(l, porttest.NewTime(time.Unix(0, 0)), &porttest.Log{}).Check(context.Background(),
		clock(&port.RunState{Owner: "pi:7311", Alive: "http://x/b/t/alive"}))
	var le *LiveError
	if !errors.As(err, &le) || le.Owner != "pi:7311" {
		t.Errorf("err = %v", err)
	}
}

func TestLiveCheckIsRetriedOnceAfterTwoSeconds(t *testing.T) {
	tm := porttest.NewTime(time.Unix(0, 0))
	l := &live{answers: []bool{false, true}}
	done := make(chan error)
	go func() {
		done <- guard(l, tm, &porttest.Log{}).Check(context.Background(), clock(&port.RunState{Owner: "o", Alive: "http://x/b/t/alive"}))
	}()
	for tm.Pending() == 0 {
		runtime.Gosched()
	}
	tm.Advance(RetryAfter)
	if err := <-done; err == nil || l.asked != 2 {
		t.Errorf("err=%v asked=%d", err, l.asked)
	}
}

func TestLeftoverRunPrintsResetHint(t *testing.T) {
	tm := porttest.NewTime(time.Unix(0, 0))
	log := &porttest.Log{}
	done := make(chan error)
	go func() {
		done <- guard(&live{}, tm, log).Check(context.Background(), clock(&port.RunState{Owner: "o", Alive: "http://x/b/t/alive"}))
	}()
	for tm.Pending() == 0 {
		runtime.Gosched()
	}
	tm.Advance(RetryAfter)
	if err := <-done; err != nil || len(log.Lines) != 1 || log.Lines[0] != ResetHint {
		t.Errorf("err=%v lines=%v", err, log.Lines)
	}
}
