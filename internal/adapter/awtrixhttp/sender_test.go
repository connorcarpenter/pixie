package awtrixhttp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp/awtrixtest"
	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

var t0 = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func dotFrame(x int) frame.Frame {
	var f frame.Frame
	f.Set(x, 0, frame.White)
	return f
}

// eventually polls cond for up to 3 s of real time.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// never checks cond stays false for 50 ms of real time.
func never(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(50 * time.Millisecond); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if cond() {
			t.Fatalf("unexpected: %s", what)
		}
	}
}

func count(c *awtrixtest.Awtrix, call string) int {
	n := 0
	for _, s := range c.CallList() {
		if strings.HasPrefix(s, call) {
			n++
		}
	}
	return n
}

func status(t *testing.T, s *Sender) port.FrameStatus {
	t.Helper()
	select {
	case st := <-s.Status():
		return st
	case <-time.After(3 * time.Second):
		t.Fatal("no frame status")
		return port.FrameStatus{}
	}
}

type senderRig struct {
	c  *awtrixtest.Awtrix
	tm *porttest.Time
	s  *Sender
}

func newSender(t *testing.T, o SenderOptions) *senderRig {
	c := awtrixtest.NewAwtrix()
	tm := porttest.NewTime(t0)
	o.Time = tm
	// The first sensor read is due at start; let it happen first.
	s := New(c.Host()).NewSender(o)
	t.Cleanup(func() {
		c.Lock()
		c.Gate = nil
		c.Unlock()
		s.Stop()
		c.Close()
	})
	eventually(t, "first sensor read", func() bool { return count(c, "GET /api/stats") == 1 })
	return &senderRig{c: c, tm: tm, s: s}
}

func TestFrameIsANotification(t *testing.T) {
	r := newSender(t, SenderOptions{})
	r.s.Frame(dotFrame(3))
	if st := status(t, r.s); !st.Waiting {
		t.Fatalf("first status %+v", st)
	}
	if st := status(t, r.s); st.Waiting || st.Err != nil {
		t.Fatalf("second status %+v", st)
	}
	r.c.Lock()
	defer r.c.Unlock()
	n := r.c.Notes[0]
	if n["stack"] != false || n["duration"] != 3.0 || n["wakeup"] != true || n["rtttl"] != nil || n["draw"] == nil {
		t.Errorf("notification %v", n)
	}
}

func TestMailboxKeepsNewestAndCapsAt8fps(t *testing.T) {
	r := newSender(t, SenderOptions{})
	gate := make(chan struct{})
	r.c.Lock()
	r.c.Gate = gate
	r.c.Unlock()
	r.s.Frame(dotFrame(1))
	status(t, r.s) // waiting
	eventually(t, "first push in flight", func() bool { return count(r.c, "POST /api/notify") == 1 })
	r.s.Frame(dotFrame(2))
	r.s.Frame(dotFrame(3))
	gate <- struct{}{}
	r.c.Lock()
	r.c.Gate = nil
	r.c.Unlock()
	// Frame 1's push ended with a newer frame queued: no Done for it.
	never(t, "a second push before 125 ms", func() bool { return count(r.c, "POST /api/notify") > 1 })
	select {
	case st := <-r.s.Status():
		t.Fatalf("status for a superseded frame: %+v", st)
	default:
	}
	r.tm.Advance(FrameEvery)
	if st := status(t, r.s); st.Waiting || st.Err != nil {
		t.Fatalf("status %+v", st)
	}
	r.c.Lock()
	defer r.c.Unlock()
	if len(r.c.Notes) != 2 {
		t.Fatalf("%d pushes, want 2 (frame 2 replaced by 3)", len(r.c.Notes))
	}
	want, _ := FrameRequest(dotFrame(3))
	if got := r.c.Bodies["POST /api/notify"]; string(got) != string(want.Body) {
		t.Error("second push is not frame 3")
	}
}

func TestFailedPushReportsError(t *testing.T) {
	r := newSender(t, SenderOptions{})
	r.c.Lock()
	r.c.Fail["POST /api/notify"] = true
	r.c.Unlock()
	r.s.Frame(dotFrame(1))
	status(t, r.s)
	if st := status(t, r.s); st.Err == nil {
		t.Error("no error")
	}
}

func TestKeepaliveResendsLastFrameSilently(t *testing.T) {
	r := newSender(t, SenderOptions{})
	r.s.Frame(dotFrame(1))
	status(t, r.s)
	status(t, r.s)
	never(t, "keepalive before 1 s", func() bool { return count(r.c, "POST /api/notify") > 1 })
	r.tm.Advance(KeepaliveAfter)
	eventually(t, "keepalive", func() bool { return count(r.c, "POST /api/notify") == 2 })
	r.tm.Advance(KeepaliveAfter)
	eventually(t, "second keepalive", func() bool { return count(r.c, "POST /api/notify") == 3 })
	select {
	case st := <-r.s.Status():
		t.Errorf("keepalive reported %+v", st)
	default:
	}
}

func TestSoundsWaitForTheMelodyAndCollapse(t *testing.T) {
	r := newSender(t, SenderOptions{})
	first := "a:d=4,o=5,b=120:c" // 500 ms
	r.s.Play(first)
	eventually(t, "first sound", func() bool { return count(r.c, "POST /api/rtttl") == 1 })
	r.s.Play("b:d=4,o=5,b=120:d")
	r.s.Play("c:d=4,o=5,b=120:e")
	never(t, "sound during the melody", func() bool { return count(r.c, "POST /api/rtttl") > 1 })
	r.tm.Advance(500*time.Millisecond + SoundGap)
	eventually(t, "second sound", func() bool { return count(r.c, "POST /api/rtttl") == 2 })
	r.c.Lock()
	defer r.c.Unlock()
	if r.c.Songs[1] != "c:d=4,o=5,b=120:e" {
		t.Errorf("songs %v", r.c.Songs)
	}
}

func TestSensorsEvery10sNotWhileAFrameWaits(t *testing.T) {
	r := newSender(t, SenderOptions{})
	select {
	case rd := <-r.s.Readings():
		if rd.Lux != 12 {
			t.Errorf("reading %+v", rd)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no reading")
	}
	r.tm.Advance(SensorsEvery)
	eventually(t, "second read", func() bool { return count(r.c, "GET /api/stats") == 2 })

	// A frame stuck in flight past the 10 s mark delays the read until 30 s.
	gate := make(chan struct{})
	r.c.Lock()
	r.c.Gate = gate
	r.c.Unlock()
	r.s.Frame(dotFrame(1))
	eventually(t, "push in flight", func() bool { return count(r.c, "POST /api/notify") == 1 })
	r.s.Frame(dotFrame(2)) // waits in the mailbox
	gate <- struct{}{}
	// Frame 2 is still capped; make the cap long by not advancing time,
	// and keep the mailbox full while sensors become due.
	r.c.Lock()
	r.c.Gate = make(chan struct{}) // hold frame 2's push
	r.c.Unlock()
	r.tm.Advance(SensorsEvery)
	eventually(t, "frame 2 in flight", func() bool { return count(r.c, "POST /api/notify") == 2 })
	if count(r.c, "GET /api/stats") != 2 {
		t.Error("read before the waiting frame")
	}
}

func TestReResolvesAfter2sOfFailures(t *testing.T) {
	moved := awtrixtest.NewAwtrix()
	defer moved.Close()
	var got string
	r := newSender(t, SenderOptions{
		Resolve: func(context.Context) (string, error) { return moved.Host(), nil },
		OnHost:  func(h string) { got = h },
	})
	r.c.Lock()
	r.c.Fail["POST /api/notify"] = true
	r.c.Unlock()
	r.s.Frame(dotFrame(1))
	status(t, r.s)
	status(t, r.s)
	r.tm.Advance(KeepaliveAfter) // keepalive fails, 1 s
	eventually(t, "keepalive", func() bool { return count(r.c, "POST /api/notify") == 2 })
	r.tm.Advance(KeepaliveAfter) // 2 s of failures: resolve
	eventually(t, "move", func() bool { return r.s.Host() == moved.Host() })
	r.s.Frame(dotFrame(2))
	r.tm.Advance(FrameEvery)
	eventually(t, "push to the new host", func() bool { return count(moved, "POST /api/notify") >= 1 })
	if got != moved.Host() {
		t.Errorf("OnHost(%q)", got)
	}
}

func TestControlGoesFirstAndStopCancels(t *testing.T) {
	r := newSender(t, SenderOptions{})
	body, err := r.s.Do(context.Background(), awtrix.GetSettings())
	if err != nil || !strings.Contains(string(body), "BLOCKN") {
		t.Fatalf("%s %v", body, err)
	}
	gate := make(chan struct{})
	r.c.Lock()
	r.c.Gate = gate
	r.c.Unlock()
	r.s.Frame(dotFrame(1))
	eventually(t, "push in flight", func() bool { return count(r.c, "POST /api/notify") == 1 })
	start := time.Now()
	r.s.Stop()
	if d := time.Since(start); d > 900*time.Millisecond {
		t.Errorf("Stop took %v", d)
	}
	if _, err := r.s.Do(context.Background(), awtrix.GetSettings()); err == nil || errors.Is(err, context.Canceled) && false {
		t.Error("Do after Stop worked")
	}
}
