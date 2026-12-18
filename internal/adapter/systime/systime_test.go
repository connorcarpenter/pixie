package systime

import (
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

func TestSleepAndStop(t *testing.T) {
	var tm Time
	start := tm.Now()
	if !port.Sleep(tm, 10*time.Millisecond, nil) || tm.Now().Sub(start) < 10*time.Millisecond {
		t.Fatal("Sleep returned early")
	}
	done := make(chan struct{})
	close(done)
	if port.Sleep(tm, time.Hour, done) {
		t.Fatal("Sleep ignored done")
	}
	x := tm.NewTimer(time.Hour)
	if !x.Stop() {
		t.Fatal("Stop of a pending timer reported false")
	}
	x.Reset(time.Millisecond)
	<-x.C()
}
