package run

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/usecase/runguard"
)

// Session timing (spec §6.4, §6.6).
const InputWait = 15 * time.Second

// Policy says what happens to the button callback after a run (§6.4).
type Policy int

const (
	// PerSession installs the callback at start and removes it at exit
	// (policy B, the default until hardware check H4).
	PerSession Policy = iota
	// KeepInstalled leaves the callback installed (policy A).
	KeepInstalled
)

// Hints printed to the user.
const (
	CrashHint = "If pixie crashes, run: pixie run --reset"
	ResetHint = "The clock was not fully restored; run: pixie run --reset"
)

// ErrDeclined means the user said no to a question.
var ErrDeclined = errors.New("cancelled")

// ErrRace means another pixie run started on the clock at the same time.
var ErrRace = errors.New("another pixie run started on this clock at the same time")

// Listener is the button listener as start needs it.
type Listener interface {
	URL() string
	AliveURL() string
	// First is closed by the first button callback.
	First() <-chan struct{}
}

// Session starts and restores one run on one clock (§6.6). It never
// uses the frame sender: Host is a direct client.
type Session struct {
	Host   port.RunHost
	Guard  runguard.Guard
	Time   port.Time
	Log    port.Log
	Policy Policy
	RunID  string
	Owner  string
	Yes    bool
	// Confirm asks a yes/no question. Without a terminal it returns an
	// error, and run fails with the reset hint.
	Confirm func(question string) (bool, error)
	// Show puts a short line on the clock (the input check).
	Show func(ctx context.Context, text string) error
	// FirewallHint is printed when no button callback arrives.
	FirewallHint string
	// CleanupCtx makes the context used to undo a failed Start (default:
	// ctx without its cancellation). The CLI ties it to Ctrl+C.
	CleanupCtx func(ctx context.Context) (context.Context, context.CancelFunc)

	state     port.RunState
	installed bool // start wrote our callback
}

func isPixieCallback(cb string) bool { return strings.Contains(cb, "/b/") }

func (s *Session) logf(l port.Level, format string, args ...any) {
	if s.Log != nil {
		s.Log.Logf(l, format, args...)
	}
}

func (s *Session) confirm(q string) error {
	ok, err := s.Confirm(q)
	if err != nil {
		return fmt.Errorf("%w (to clean up a stuck clock: pixie run --reset)", err)
	}
	if !ok {
		return ErrDeclined
	}
	return nil
}

// Start runs the start sequence (§6.6 steps 1–9; the listener l is
// already up). On failure it restores whatever it changed.
func (s *Session) Start(ctx context.Context, l Listener) error {
	s.logf(port.Info, "%s", CrashHint)
	h := s.Host
	// 1. Read.
	blockn, err := h.BlockNav(ctx)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	cb, hasCB, err := h.Callback(ctx)
	if err != nil {
		return fmt.Errorf("read /dev.json: %w", err)
	}
	old, found, err := h.ReadRunFile(ctx)
	if err != nil {
		return fmt.Errorf("read the run file: %w", err)
	}
	var before port.RunState
	if found {
		if s.Guard.IsLive(ctx, old) {
			return &runguard.LiveError{Owner: old.Owner}
		}
		if old.Phase == port.PhaseRunning {
			// The owner may be alive but unreachable from here: always ask.
			if err := s.confirm(fmt.Sprintf("A pixie run on %s may still be using this clock. Take it over?", old.Owner)); err != nil {
				return err
			}
		}
		// 2. Inherit the dead run's before-values.
		before = old
	} else {
		// 2. Read them now.
		before.BlocknBefore = &blockn
		v := ""
		if hasCB && !isPixieCallback(cb) {
			v = cb
		}
		if bcb, hasKey, bfound, err := h.BackupCallback(ctx); err != nil {
			return fmt.Errorf("read /dev.json backup: %w", err)
		} else if bfound && (isPixieCallback(cb) || !hasCB) {
			v = ""
			if hasKey {
				v = bcb
			}
		}
		before.CallbackBefore = &v
	}
	// 3. Confirm a reboot.
	needInstall := !hasCB || cb != l.URL()
	if needInstall && !s.Yes {
		if err := s.confirm("pixie restarts the clock to install its button callback (and again at exit). Continue?"); err != nil {
			return err
		}
	}
	// 5. Run file, read back.
	s.state = port.RunState{
		RunID: s.RunID, Owner: s.Owner, Alive: l.AliveURL(), Phase: port.PhaseStarting,
		BlocknBefore: before.BlocknBefore, CallbackBefore: before.CallbackBefore,
	}
	if err := h.WriteRunFile(ctx, s.state); err != nil {
		return fmt.Errorf("write the run file: %w", err)
	}
	if err := s.ours(ctx); err != nil {
		return err
	}
	fail := func(err error) error {
		cctx, cancel := s.cleanupCtx(ctx)
		defer cancel()
		if rerr := s.Restore(cctx); rerr != nil {
			return errors.Join(err, rerr)
		}
		return err
	}
	// 6. Block the clock's own button actions.
	if err := h.SetBlockNav(ctx, true); err != nil {
		return fail(fmt.Errorf("block the clock's buttons: %w", err))
	}
	// 7. Install the callback.
	if needInstall {
		if err := h.BackupDevConfig(ctx); err != nil {
			return fail(fmt.Errorf("back up /dev.json: %w", err))
		}
		url := l.URL()
		s.installed = true
		if err := h.SetCallback(ctx, &url); err != nil {
			return fail(fmt.Errorf("write /dev.json: %w", err))
		}
		s.logf(port.Info, "Restarting the clock…")
		if err := h.Reboot(ctx); err != nil {
			return fail(fmt.Errorf("restart the clock: %w", err))
		}
	}
	// 8. Input check.
	if s.Show != nil {
		if err := s.Show(ctx, "PRESS"); err != nil {
			s.logf(port.Debug, "input check: %v", err)
		}
	}
	s.logf(port.Info, "Press any button on the clock…")
	if !s.waitFirst(ctx, l) {
		if ctx.Err() != nil {
			return fail(ctx.Err())
		}
		if needInstall {
			s.logf(port.Warn, "No button press reached pixie. %s", s.FirewallHint)
			return fail(errors.New("no button press reached pixie in 15 s"))
		}
		s.logf(port.Warn, "No button press yet; if buttons do nothing: %s", s.FirewallHint)
	}
	// 9. Running.
	if err := s.ours(ctx); err != nil {
		if errors.Is(err, ErrRace) {
			return err // another run owns the clock and its cleanup now
		}
		return fail(err)
	}
	s.state.Phase = port.PhaseRunning
	if err := h.WriteRunFile(ctx, s.state); err != nil {
		return fail(fmt.Errorf("write the run file: %w", err))
	}
	return nil
}

func (s *Session) waitFirst(ctx context.Context, l Listener) bool {
	tm := s.Time.NewTimer(InputWait)
	defer tm.Stop()
	select {
	case <-l.First():
		return true
	case <-tm.C():
		return false
	case <-ctx.Done():
		return false
	}
}

// ours checks the run file is still ours.
func (s *Session) ours(ctx context.Context) error {
	got, found, err := s.Host.ReadRunFile(ctx)
	if err != nil {
		return fmt.Errorf("read the run file back: %w", err)
	}
	if !found || got.RunID != s.RunID {
		return ErrRace
	}
	return nil
}

// cleanupCtx is the context for undoing a failed Start: not the
// (possibly cancelled) run context.
func (s *Session) cleanupCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.CleanupCtx != nil {
		return s.CleanupCtx(ctx)
	}
	return context.WithCancel(context.WithoutCancel(ctx))
}

// Restore undoes the run (§6.6 restore). Use a context that is not the
// cancelled run context. Safe to repeat.
func (s *Session) Restore(ctx context.Context) error {
	return s.restore(ctx, true)
}

func (s *Session) restore(ctx context.Context, own bool) error {
	h := s.Host
	cur, found, err := h.ReadRunFile(ctx)
	if err != nil {
		s.logf(port.Warn, "%s", ResetHint)
		return fmt.Errorf("read the run file: %w", err)
	}
	if !found {
		return nil
	}
	if own && cur.RunID != s.RunID {
		return nil // someone else's now
	}
	if !own && s.Guard.IsLive(ctx, cur) {
		return &runguard.LiveError{Owner: cur.Owner}
	}
	var errs []error
	step := func(what string, err error) bool {
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", what, err))
			return false
		}
		return true
	}
	if ctx.Err() == nil {
		cur.Phase = port.PhaseStopping
		step("mark the run as stopping", h.WriteRunFile(ctx, cur))
	} else {
		step("restore", ctx.Err())
	}
	if cur.BlocknBefore != nil && ctx.Err() == nil {
		step("unblock the clock's buttons", h.SetBlockNav(ctx, *cur.BlocknBefore))
	}
	if s.Policy == PerSession && cur.CallbackBefore != nil && ctx.Err() == nil {
		errs = append(errs, s.restoreCallback(ctx, *cur.CallbackBefore)...)
	}
	if len(errs) == 0 && ctx.Err() == nil {
		step("delete the run file", h.DeleteRunFile(ctx))
	}
	if ctx.Err() != nil && len(errs) == 0 {
		errs = append(errs, ctx.Err())
	}
	if len(errs) > 0 {
		s.logf(port.Warn, "%s", ResetHint)
		return errors.Join(errs...)
	}
	return nil
}

// restoreCallback puts button_callback back to before ("" removes it),
// rebooting only if it changes, then deletes the backup.
func (s *Session) restoreCallback(ctx context.Context, before string) []error {
	h := s.Host
	cb, hasCB, err := h.Callback(ctx)
	if err != nil {
		return []error{fmt.Errorf("read /dev.json: %w", err)}
	}
	if hasCB != (before != "") || cb != before {
		var v *string
		if before != "" {
			v = &before
		}
		if err := h.SetCallback(ctx, v); err != nil {
			return []error{fmt.Errorf("restore /dev.json: %w", err)}
		}
		s.logf(port.Info, "Restarting the clock…")
		if err := h.Reboot(ctx); err != nil {
			return []error{fmt.Errorf("restart the clock: %w", err)}
		}
	}
	if err := h.DeleteDevBackup(ctx); err != nil {
		return []error{fmt.Errorf("delete the /dev.json backup: %w", err)}
	}
	return nil
}

// Reset restores after a crashed run (pixie run --reset).
func (s *Session) Reset(ctx context.Context) error {
	_, found, err := s.Host.ReadRunFile(ctx)
	if err != nil {
		return fmt.Errorf("read the run file: %w", err)
	}
	if found {
		pol := s.Policy
		s.Policy = PerSession // reset always takes the callback out
		defer func() { s.Policy = pol }()
		if err := s.restore(ctx, false); err != nil {
			return err
		}
		s.logf(port.Info, "Restored the clock.")
		return nil
	}
	cb, _, err := s.Host.Callback(ctx)
	if err != nil {
		return fmt.Errorf("read /dev.json: %w", err)
	}
	if !isPixieCallback(cb) {
		s.logf(port.Info, "Nothing to reset: no pixie run file and no pixie button callback.")
		return nil
	}
	if err := s.uninstall(ctx); err != nil {
		return err
	}
	if err := s.Host.SetBlockNav(ctx, false); err != nil {
		return fmt.Errorf("unblock the clock's buttons: %w", err)
	}
	s.logf(port.Info, "Removed pixie's button callback and unblocked the buttons.")
	return nil
}

// Uninstall removes pixie's button callback (policy A), refusing while a
// run is live.
func (s *Session) Uninstall(ctx context.Context) error {
	cur, found, err := s.Host.ReadRunFile(ctx)
	if err != nil {
		return fmt.Errorf("read the run file: %w", err)
	}
	if found {
		if s.Guard.IsLive(ctx, cur) {
			return &runguard.LiveError{Owner: cur.Owner}
		}
		return errors.New("a crashed run left its run file; run: pixie run --reset")
	}
	return s.uninstall(ctx)
}

func (s *Session) uninstall(ctx context.Context) error {
	before := ""
	bcb, hasKey, bfound, err := s.Host.BackupCallback(ctx)
	if err != nil {
		return fmt.Errorf("read /dev.json backup: %w", err)
	}
	if bfound && hasKey && !isPixieCallback(bcb) {
		before = bcb
	}
	if errs := s.restoreCallback(ctx, before); len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}
