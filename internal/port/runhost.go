package port

import "context"

// RunState is the run file on the clock (§6.6). A nil *Before field is
// unknown and left alone on restore.
type RunState struct {
	RunID          string
	Owner          string
	Alive          string
	Phase          string
	BlocknBefore   *bool
	CallbackBefore *string
}

// Run phases.
const (
	PhaseStarting = "starting"
	PhaseRunning  = "running"
	PhaseStopping = "stopping"
)

// RunHost is the direct client that run's start and restore use; never
// the frame sender.
type RunHost interface {
	// ReadRunFile returns the run file; found is false if it is absent.
	ReadRunFile(ctx context.Context) (s RunState, found bool, err error)
	WriteRunFile(ctx context.Context, s RunState) error
	DeleteRunFile(ctx context.Context) error
	// Callback returns /dev.json's button_callback; absent /dev.json or
	// key gives "", false.
	Callback(ctx context.Context) (string, bool, error)
	// SetCallback writes button_callback (nil removes it), keeping the
	// other keys of /dev.json.
	SetCallback(ctx context.Context, cb *string) error
	// BackupDevConfig copies /dev.json to the backup, unless a backup
	// exists. An absent /dev.json is backed up as an empty document.
	BackupDevConfig(ctx context.Context) error
	// BackupCallback returns button_callback of the backup; found is false
	// if there is no backup.
	BackupCallback(ctx context.Context) (cb string, hasKey, found bool, err error)
	DeleteDevBackup(ctx context.Context) error
	BlockNav(ctx context.Context) (bool, error)
	SetBlockNav(ctx context.Context, on bool) error
	// Reboot restarts the clock and returns when it answers again.
	Reboot(ctx context.Context) error
}

// LiveCheck asks another pixie run whether it is alive (GET <alive> → 200).
type LiveCheck interface {
	Alive(ctx context.Context, url string) bool
}
