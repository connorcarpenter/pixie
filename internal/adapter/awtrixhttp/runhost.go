package awtrixhttp

import (
	"context"
	"encoding/json"

	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/port"
)

var _ port.RunHost = (*Clock)(nil)

// ReadRunFile returns the run file (§6.6); found is false on 404.
func (c *Clock) ReadRunFile(ctx context.Context) (port.RunState, bool, error) {
	data, err := c.T.Do(ctx, awtrix.ReadFile(awtrix.RunPath))
	if IsNotFound(err) {
		return port.RunState{}, false, nil
	}
	if err != nil {
		return port.RunState{}, false, err
	}
	r, err := awtrix.ParseRunFile(data)
	if err != nil {
		return port.RunState{}, true, err
	}
	return port.RunState{RunID: r.RunID, Owner: r.Owner, Alive: r.Alive, Phase: r.Phase,
		BlocknBefore: r.BlocknBefore, CallbackBefore: r.CallbackBefore}, true, nil
}

// WriteRunFile writes the run file.
func (c *Clock) WriteRunFile(ctx context.Context, s port.RunState) error {
	r := awtrix.RunFile{RunID: s.RunID, Owner: s.Owner, Alive: s.Alive, Phase: s.Phase,
		BlocknBefore: s.BlocknBefore, CallbackBefore: s.CallbackBefore}
	_, err := c.T.Do(ctx, awtrix.WriteFile(awtrix.RunPath, r.Encode()))
	return err
}

// DeleteRunFile deletes the run file; an absent file is not an error.
func (c *Clock) DeleteRunFile(ctx context.Context) error { return c.deleteFile(ctx, awtrix.RunPath) }

func (c *Clock) deleteFile(ctx context.Context, path string) error {
	_, err := c.T.Do(ctx, awtrix.DeleteFile(path))
	if IsNotFound(err) {
		return nil
	}
	return err
}

// devConfig reads a /dev.json-format file; found is false on 404. A
// document that does not parse is an error (§6.4).
func (c *Clock) devConfig(ctx context.Context, path string) (awtrix.DevConfig, bool, error) {
	data, err := c.T.Do(ctx, awtrix.ReadFile(path))
	if IsNotFound(err) {
		return awtrix.DevConfig{}, false, nil
	}
	if err != nil {
		return awtrix.DevConfig{}, false, err
	}
	if len(data) == 0 {
		return awtrix.DevConfig{}, true, nil
	}
	d, err := awtrix.ParseDevConfig(data)
	return d, true, err
}

// Callback returns button_callback of /dev.json.
func (c *Clock) Callback(ctx context.Context) (string, bool, error) {
	d, _, err := c.devConfig(ctx, awtrix.DevPath)
	if err != nil || d.ButtonCallback == nil {
		return "", false, err
	}
	return *d.ButtonCallback, true, nil
}

// SetCallback writes button_callback, keeping the other keys of /dev.json.
func (c *Clock) SetCallback(ctx context.Context, cb *string) error {
	d, _, err := c.devConfig(ctx, awtrix.DevPath)
	if err != nil {
		return err
	}
	d.ButtonCallback = cb
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = c.T.Do(ctx, awtrix.WriteFile(awtrix.DevPath, data))
	return err
}

// BackupDevConfig copies /dev.json to the backup unless one exists.
func (c *Clock) BackupDevConfig(ctx context.Context) error {
	if _, found, err := c.devConfig(ctx, awtrix.DevBackupPath); err != nil || found {
		return err
	}
	data, err := c.T.Do(ctx, awtrix.ReadFile(awtrix.DevPath))
	if IsNotFound(err) {
		data, err = []byte("{}"), nil
	}
	if err != nil {
		return err
	}
	_, err = c.T.Do(ctx, awtrix.WriteFile(awtrix.DevBackupPath, data))
	return err
}

// BackupCallback returns button_callback of the backup.
func (c *Clock) BackupCallback(ctx context.Context) (string, bool, bool, error) {
	d, found, err := c.devConfig(ctx, awtrix.DevBackupPath)
	if err != nil || !found {
		return "", false, found, err
	}
	if d.ButtonCallback == nil {
		return "", false, true, nil
	}
	return *d.ButtonCallback, true, true, nil
}

// DeleteDevBackup deletes the backup.
func (c *Clock) DeleteDevBackup(ctx context.Context) error {
	return c.deleteFile(ctx, awtrix.DevBackupPath)
}

// BlockNav reads the BLOCKN setting.
func (c *Clock) BlockNav(ctx context.Context) (bool, error) {
	s, err := c.settings(ctx)
	if err != nil {
		return false, err
	}
	return s.BLOCKN != nil && *s.BLOCKN, nil
}

// SetBlockNav writes the BLOCKN setting.
func (c *Clock) SetBlockNav(ctx context.Context, on bool) error {
	return c.postSettings(ctx, awtrix.Settings{BLOCKN: awtrix.Bool(on)})
}
