// Package config stores pixie's user config (§5.5) and reads the user's
// files: port.ConfigStore and port.UserFiles.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/connorcarpenter/pixie/internal/port"
)

// Store is the config file Dir/config.json, changed under an advisory
// lock on Dir/config.json.lock and saved atomically.
type Store struct {
	Dir string
}

var _ port.ConfigStore = Store{}

// DefaultDir returns os.UserConfigDir()/pixie.
func DefaultDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "pixie"), nil
}

func (s Store) path() string { return filepath.Join(s.Dir, "config.json") }

// Load reads the config; an absent file is an empty config.
func (s Store) Load() (port.Config, error) {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return port.Config{}, nil
	}
	if err != nil {
		return port.Config{}, err
	}
	var c port.Config
	if err := json.Unmarshal(data, &c); err != nil {
		return port.Config{}, fmt.Errorf("%s: %w", s.path(), err)
	}
	return c, nil
}

// Update reads the config, applies fn and saves it, under the lock. If fn
// fails nothing is saved.
func (s Store) Update(fn func(*port.Config) error) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	unlock, err := lock(s.path() + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	c, err := s.Load()
	if err != nil {
		return err
	}
	if err := fn(&c); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path(), append(data, '\n'))
}

// writeAtomic writes data to a temporary file in the same folder and
// renames it over path, so readers see the old or the new file.
func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*.json")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after the rename
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Files is the port.UserFiles of this computer.
type Files struct {
	Dir string // the config folder; icons are in Dir/icons
}

var _ port.UserFiles = Files{}

// IconDir is the user icon folder.
func (f Files) IconDir() string { return filepath.Join(f.Dir, "icons") }

// Icons returns the .pix and .gif files of the icon folder, keyed by file
// name. An absent folder has no icons.
func (f Files) Icons() (map[string][]byte, error) {
	entries, err := os.ReadDir(f.IconDir())
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !(strings.HasSuffix(name, ".pix") || strings.HasSuffix(name, ".gif")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(f.IconDir(), name))
		if err != nil {
			return nil, err
		}
		out[name] = data
	}
	return out, nil
}

// ReadFile reads a file given on the command line.
func (Files) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }
