package run

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
	"github.com/connorcarpenter/pixie/internal/usecase/runguard"
)

const ourURL = "http://10.0.0.7:7311/b/tok"

type fakeListener struct{ first chan struct{} }

func (fakeListener) URL() string                { return ourURL }
func (fakeListener) AliveURL() string           { return ourURL + "/alive" }
func (l fakeListener) First() <-chan struct{} { return l.first }

func pressed() fakeListener {
	l := fakeListener{first: make(chan struct{})}
	close(l.first)
	return l
}

type live map[string]bool

func (l live) Alive(_ context.Context, url string) bool { return l[url] }

type sessRig struct {
	h    *porttest.RunHost
	tm   *porttest.Time
	log  *porttest.Log
	s    *Session
	asks []string
	tty  bool
	say  bool
}

func newSess(h *porttest.RunHost) *sessRig {
	r := &sessRig{h: h, tm: porttest.NewTime(time.Unix(0, 0)), log: &porttest.Log{}, tty: true, say: true}
	r.s = &Session{
		Host: h, Time: r.tm, Log: r.log, RunID: "me", Owner: "laptop:1",
		Guard:        runguard.Guard{Live: live{}, Time: r.tm},
		FirewallHint: "open port 7311",
		Confirm: func(q string) (bool, error) {
			r.asks = append(r.asks, q)
			if !r.tty {
				return false, errors.New("no terminal")
			}
			return r.say, nil
		},
	}
	return r
}

// drive runs f while advancing fake time, until f returns.
func (r *sessRig) drive(f func() error) error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	for {
		select {
		case err := <-done:
			return err
		case <-time.After(time.Millisecond):
			r.tm.Advance(500 * time.Millisecond)
		}
	}
}

func str(s string) *string { return &s }

// clean is a clock with a foreign callback and no pixie state.
func clean() *porttest.RunHost {
	return &porttest.RunHost{DevCB: str("http://ha/x"), DevFile: true}
}

func TestStartAndRestoreHappyPath(t *testing.T) {
	h := clean()
	r := newSess(h)
	if err := r.s.Start(context.Background(), pressed()); err != nil {
		t.Fatal(err)
	}
	if h.Run == nil || h.Run.Phase != port.PhaseRunning || !h.Blockn || *h.DevCB != ourURL || h.Reboots != 1 {
		t.Fatalf("after start: %+v blockn=%v cb=%v reboots=%d", h.Run, h.Blockn, *h.DevCB, h.Reboots)
	}
	if *h.Run.CallbackBefore != "http://ha/x" || *h.Run.BlocknBefore {
		t.Errorf("before values %+v", h.Run)
	}
	if len(r.asks) != 1 {
		t.Errorf("asks %v", r.asks)
	}
	if !slices.Contains(r.log.Lines, "info: "+CrashHint) && !strings.Contains(strings.Join(r.log.Lines, "\n"), CrashHint) {
		t.Errorf("no crash hint: %v", r.log.Lines)
	}
	if err := r.s.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.Run != nil || h.Blockn || *h.DevCB != "http://ha/x" || h.Reboots != 2 || h.BackupOK {
		t.Errorf("after restore: run=%v blockn=%v cb=%v reboots=%d backup=%v", h.Run, h.Blockn, *h.DevCB, h.Reboots, h.BackupOK)
	}
}

func TestYesSkipsRebootQuestionAndKeepInstalledKeepsCallback(t *testing.T) {
	h := clean()
	r := newSess(h)
	r.s.Yes, r.s.Policy = true, KeepInstalled
	if err := r.s.Start(context.Background(), pressed()); err != nil {
		t.Fatal(err)
	}
	if len(r.asks) != 0 {
		t.Errorf("asked %v", r.asks)
	}
	if err := r.s.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if *h.DevCB != ourURL || h.Reboots != 1 || h.Blockn {
		t.Errorf("cb=%v reboots=%d blockn=%v", *h.DevCB, h.Reboots, h.Blockn)
	}
	// Next run: callback already ours, no reboot, no question.
	r2 := newSess(h)
	if err := r2.s.Start(context.Background(), pressed()); err != nil {
		t.Fatal(err)
	}
	if h.Reboots != 1 || len(r2.asks) != 0 {
		t.Errorf("reboots=%d asks=%v", h.Reboots, r2.asks)
	}
}

func TestDeclineChangesNothing(t *testing.T) {
	h := clean()
	r := newSess(h)
	r.say = false
	if err := r.s.Start(context.Background(), pressed()); !errors.Is(err, ErrDeclined) {
		t.Fatal(err)
	}
	if h.Run != nil || h.Blockn || h.Reboots != 0 {
		t.Error("changed the clock")
	}
}

// Each failing start step: restore undoes exactly what was done.
func TestStartStepFailuresRestore(t *testing.T) {
	for _, tc := range []struct {
		fail    string
		reboots int
	}{
		{"WriteRunFile starting", 0},
		{"SetBlockNav true", 0},
		{"BackupDevConfig", 0},
		{"SetCallback", 0},
		{"Reboot", 0},
	} {
		t.Run(tc.fail, func(t *testing.T) {
			h := clean()
			h.FailOn = map[string]bool{tc.fail: true}
			r := newSess(h)
			if err := r.s.Start(context.Background(), pressed()); err == nil {
				t.Fatal("no error")
			}
			if tc.fail == "Reboot" {
				// The callback was written; restore's reboot fails again
				// here, so the run file stays for --reset.
				if h.Run == nil || h.Run.Phase != port.PhaseStopping || h.Blockn {
					t.Errorf("run=%+v blockn=%v", h.Run, h.Blockn)
				}
				return
			}
			if h.Run != nil || h.Blockn || *h.DevCB != "http://ha/x" || h.Reboots != tc.reboots {
				t.Errorf("run=%+v blockn=%v cb=%v reboots=%d calls=%v", h.Run, h.Blockn, *h.DevCB, h.Reboots, h.Calls)
			}
			if tc.fail == "BackupDevConfig" && slices.Contains(h.Calls, "SetCallback") {
				t.Error("restore touched /dev.json though start never did")
			}
		})
	}
}

// racer is a listener whose input check lets another run take the file.
type racer struct {
	fakeListener
	h *porttest.RunHost
}

func (l racer) First() <-chan struct{} {
	l.h.Run = &port.RunState{RunID: "other", Phase: port.PhaseStarting}
	return l.first
}

func TestStartRaceReadBack(t *testing.T) {
	for _, nth := range []int{1, 2} {
		h := clean()
		var l Listener = pressed()
		if nth == 1 {
			h.AfterWrite = func(h *porttest.RunHost) {
				h.Run = &port.RunState{RunID: "other", Phase: port.PhaseStarting}
			}
		} else {
			l = racer{pressed(), h}
		}
		r := newSess(h)
		r.s.Yes = true
		if err := r.s.Start(context.Background(), l); !errors.Is(err, ErrRace) {
			t.Fatalf("read-back %d: %v", nth, err)
		}
		if h.Run.RunID != "other" {
			t.Errorf("read-back %d: touched the other run's file", nth)
		}
		if nth == 1 && (h.Blockn || h.Reboots != 0) {
			t.Error("first read-back: changed the clock")
		}
	}
}

func TestLiveRunRefused(t *testing.T) {
	h := clean()
	h.Run = &port.RunState{RunID: "x", Owner: "pi:9", Alive: "http://pi/alive", Phase: port.PhaseRunning}
	r := newSess(h)
	r.s.Guard.Live = live{"http://pi/alive": true}
	var le *runguard.LiveError
	if err := r.s.Start(context.Background(), pressed()); !errors.As(err, &le) || le.Owner != "pi:9" {
		t.Fatal(err)
	}
}

func TestLeftoverRunningNeedsConfirmationEvenWithYes(t *testing.T) {
	leftover := func() *porttest.RunHost {
		h := &porttest.RunHost{DevCB: str("http://old/b/zz"), DevFile: true, Blockn: true}
		h.Run = &port.RunState{RunID: "dead", Owner: "pi:9", Alive: "http://pi/alive", Phase: port.PhaseRunning,
			BlocknBefore: new(bool), CallbackBefore: str("")}
		return h
	}
	h := leftover()
	r := newSess(h)
	r.s.Yes, r.tty = true, false
	err := r.drive(func() error { return r.s.Start(context.Background(), pressed()) })
	if err == nil || !strings.Contains(err.Error(), "--reset") {
		t.Fatalf("no tty: %v", err)
	}
	if h.Run.RunID != "dead" {
		t.Error("changed the clock")
	}
	h = leftover()
	r = newSess(h)
	r.s.Yes = true
	if err := r.drive(func() error { return r.s.Start(context.Background(), pressed()) }); err != nil {
		t.Fatal(err)
	}
	if len(r.asks) != 1 || h.Run.RunID != "me" || *h.Run.CallbackBefore != "" || *h.Run.BlocknBefore {
		t.Errorf("asks=%v run=%+v", r.asks, h.Run)
	}
	r.s.Restore(context.Background())
	if h.DevCB != nil || h.Blockn {
		t.Errorf("inherited before-values not restored: cb=%v blockn=%v", h.DevCB, h.Blockn)
	}
}

func TestPixieCallbackUsesBackup(t *testing.T) {
	h := &porttest.RunHost{DevCB: str("http://old/b/zz"), DevFile: true,
		Backup: str("http://ha/x"), BackupOK: true, HasBkKey: true}
	r := newSess(h)
	r.s.Yes = true
	if err := r.s.Start(context.Background(), pressed()); err != nil {
		t.Fatal(err)
	}
	if *h.Run.CallbackBefore != "http://ha/x" {
		t.Errorf("before %q", *h.Run.CallbackBefore)
	}
}

func TestInputCheckTimeout(t *testing.T) {
	h := clean()
	r := newSess(h)
	r.s.Yes = true
	l := fakeListener{first: make(chan struct{})}
	err := r.drive(func() error { return r.s.Start(context.Background(), l) })
	if err == nil || !strings.Contains(strings.Join(r.log.Lines, "\n"), "open port 7311") {
		t.Fatalf("%v %v", err, r.log.Lines)
	}
	if h.Run != nil || h.Blockn || *h.DevCB != "http://ha/x" {
		t.Error("not restored")
	}
	// Already installed: only a warning.
	h = &porttest.RunHost{DevCB: str(ourURL), DevFile: true}
	r = newSess(h)
	if err := r.drive(func() error { return r.s.Start(context.Background(), l) }); err != nil {
		t.Fatal(err)
	}
}

func TestRestorePartialFailureKeepsRunFile(t *testing.T) {
	h := clean()
	r := newSess(h)
	r.s.Yes = true
	if err := r.s.Start(context.Background(), pressed()); err != nil {
		t.Fatal(err)
	}
	h.FailOn = map[string]bool{"SetCallback": true}
	if err := r.s.Restore(context.Background()); err == nil {
		t.Fatal("no error")
	}
	if h.Run == nil || h.Run.Phase != port.PhaseStopping || h.Blockn {
		t.Errorf("run=%+v blockn=%v", h.Run, h.Blockn)
	}
	if !strings.Contains(strings.Join(r.log.Lines, "\n"), "--reset") {
		t.Error("no reset hint")
	}
	h.FailOn = nil
	if err := r.s.Restore(context.Background()); err != nil || h.Run != nil {
		t.Errorf("second restore: %v %+v", err, h.Run)
	}
}

func TestSecondCtrlCStopsRestore(t *testing.T) {
	h := clean()
	r := newSess(h)
	r.s.Yes = true
	if err := r.s.Start(context.Background(), pressed()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.s.Restore(ctx); err == nil {
		t.Fatal("no error")
	}
	if h.Run == nil || !strings.Contains(strings.Join(r.log.Lines, "\n"), "--reset") {
		t.Error("run file gone or no hint")
	}
}

func TestRestoreLeavesOthersRun(t *testing.T) {
	h := clean()
	h.Run = &port.RunState{RunID: "other"}
	r := newSess(h)
	if err := r.s.Restore(context.Background()); err != nil || h.Run.RunID != "other" || len(h.Calls) != 1 {
		t.Errorf("%v %v", err, h.Calls)
	}
}

func TestReset(t *testing.T) {
	// With a run file (dead).
	h := clean()
	h.Blockn, h.DevCB = true, str(ourURL)
	h.Run = &port.RunState{RunID: "dead", Phase: port.PhaseRunning, BlocknBefore: new(bool), CallbackBefore: str("http://ha/x")}
	r := newSess(h)
	if err := r.drive(func() error { return r.s.Reset(context.Background()) }); err != nil {
		t.Fatal(err)
	}
	if h.Run != nil || h.Blockn || *h.DevCB != "http://ha/x" {
		t.Errorf("run=%v blockn=%v cb=%v", h.Run, h.Blockn, *h.DevCB)
	}
	// No run file, pixie callback.
	h = &porttest.RunHost{DevCB: str(ourURL), DevFile: true, Blockn: true}
	r = newSess(h)
	if err := r.s.Reset(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.DevCB != nil || h.Blockn || h.Reboots != 1 {
		t.Errorf("cb=%v blockn=%v", h.DevCB, h.Blockn)
	}
	// Neither: nothing changes.
	h = clean()
	r = newSess(h)
	if err := r.s.Reset(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range h.Calls {
		if strings.HasPrefix(c, "Set") || c == "Reboot" || strings.HasPrefix(c, "Write") || strings.HasPrefix(c, "Delete") {
			t.Errorf("changed: %v", h.Calls)
		}
	}
}

func TestUninstall(t *testing.T) {
	h := &porttest.RunHost{DevCB: str(ourURL), DevFile: true, Backup: str("http://ha/x"), BackupOK: true, HasBkKey: true}
	h.Run = &port.RunState{RunID: "x", Owner: "pi:9", Alive: "http://pi/alive"}
	r := newSess(h)
	r.s.Guard.Live = live{"http://pi/alive": true}
	var le *runguard.LiveError
	if err := r.s.Uninstall(context.Background()); !errors.As(err, &le) {
		t.Fatalf("live run: %v", err)
	}
	h.Run = nil
	if err := r.s.Uninstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	if *h.DevCB != "http://ha/x" || h.BackupOK || h.Reboots != 1 {
		t.Errorf("cb=%v backup=%v", *h.DevCB, h.BackupOK)
	}
}

// flakyRead fails the next ReadRunFile once it is armed.
type flakyRead struct {
	*porttest.RunHost
	armed bool
}

func (f *flakyRead) ReadRunFile(ctx context.Context) (port.RunState, bool, error) {
	if f.armed {
		f.armed = false
		return port.RunState{}, false, errors.New("timeout")
	}
	return f.RunHost.ReadRunFile(ctx)
}

// armer arms the flaky read during the input check.
type armer struct {
	fakeListener
	f *flakyRead
}

func (l armer) First() <-chan struct{} {
	l.f.armed = true
	return l.first
}

func TestStartFinalReadBackErrorRestores(t *testing.T) {
	h := clean()
	f := &flakyRead{RunHost: h}
	r := newSess(h)
	r.s.Host = f
	r.s.Yes = true
	if err := r.s.Start(context.Background(), armer{pressed(), f}); err == nil {
		t.Fatal("start succeeded")
	}
	if h.Blockn || h.Run != nil || (h.DevCB != nil && *h.DevCB == ourURL) {
		t.Errorf("clock left taken over: blockn=%v run=%v cb=%v", h.Blockn, h.Run, h.DevCB)
	}
}
