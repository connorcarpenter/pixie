package awtrix

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// ManifestPath holds the names of pixie's apps that made themselves the
// only app (§5.2). The shape is unchanged from older pixie versions.
const ManifestPath = "/pixie.json"

// LegacyOnlyApp is the app that pixie versions before the manifest made
// the only app.
const LegacyOnlyApp = "pixie"

// Manifest is the content of ManifestPath.
type Manifest struct {
	Only []string `json:"only"`
}

// ParseManifest parses ManifestPath.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", ManifestPath, err)
	}
	return m, nil
}

// Encode returns the manifest file; an empty list is written as [].
func (m Manifest) Encode() []byte {
	if m.Only == nil {
		m.Only = []string{}
	}
	data, _ := json.Marshal(m)
	return data
}

// SeedManifest returns the manifest of a clock without one: if app
// rotation is off, an older pixie demo made itself the only app.
func SeedManifest(s Settings) Manifest {
	if s.ATRANS != nil && !*s.ATRANS {
		return Manifest{Only: []string{LegacyOnlyApp}}
	}
	return Manifest{Only: []string{}}
}

// Op is what happens to an app.
type Op int

const (
	ShowOnly   Op = iota // show the app as the only app
	ShowShared           // show the app among the others
	Stop                 // remove the app
)

// Decision is what to write to the clock for an Op.
type Decision struct {
	Manifest      Manifest
	WriteManifest bool
	Settings      *Settings // nil: leave the settings alone
	Reboot        bool      // a built-in app toggle changes (F10)
}

// Decide returns the manifest and settings for op on app name, given the
// current manifest (found false: the file is absent, m is ignored and a
// manifest is seeded from cur) and the current settings.
//
// An app becoming the only app turns rotation and the built-in apps off;
// the last only app going turns them on. A shared app never touches the
// settings.
func Decide(m Manifest, found bool, cur Settings, name string, op Op) Decision {
	if !found {
		m = SeedManifest(cur)
	}
	only := op == ShowOnly
	had := slices.Contains(m.Only, name)
	d := Decision{Manifest: Manifest{Only: slices.Clone(m.Only)}}
	if d.Manifest.Only == nil {
		d.Manifest.Only = []string{}
	}
	if only == had && found {
		return d
	}
	d.WriteManifest = true
	if only && !had {
		d.Manifest.Only = append(d.Manifest.Only, name)
	}
	if !only {
		d.Manifest.Only = slices.DeleteFunc(d.Manifest.Only, func(s string) bool { return s == name })
	}
	var want *Settings
	switch {
	case only:
		s := AppSettings(false)
		want = &s
	case had && len(d.Manifest.Only) == 0:
		s := AppSettings(true)
		want = &s
	}
	if want != nil {
		d.Settings = want
		for _, k := range BuiltinApps {
			if isOn(*cur.builtin(k)) != **want.builtin(k) {
				d.Reboot = true
			}
		}
	}
	return d
}

// isOn reads a built-in app toggle; absent means on (the firmware default).
func isOn(b *bool) bool { return b == nil || *b }

var appName = regexp.MustCompile(`^[a-z0-9_-]{1,16}$`)

// ValidAppName checks that name is 1–16 characters of [a-z0-9_-], so icon
// paths stay within LittleFS's 31-character name limit (§5.3).
func ValidAppName(name string) error {
	if !appName.MatchString(name) {
		return fmt.Errorf("app name %q: use 1 to 16 characters of a-z, 0-9, _ and -", name)
	}
	return nil
}

// IconName returns the icon name of app for the GIF data: <app>-<hash8>,
// the first 8 hex characters of its SHA-256. A changed icon gets a new
// name, so the clock shows it without a reboot (§5.3, F13).
func IconName(app string, gif []byte) string {
	sum := sha256.Sum256(gif)
	return app + "-" + hex.EncodeToString(sum[:4])
}

// IconPath returns the file of an icon name.
func IconPath(icon string) string { return "/ICONS/" + icon + ".gif" }

var hash8 = regexp.MustCompile(`^[0-9a-f]{8}$`)

// IsAppIcon reports whether file (a name in /ICONS) is an icon of app:
// <app>-<hash8>.gif or the legacy <app>.gif. An app literally named
// <app>-<hash8> would match too; pixie does not name apps that way.
func IsAppIcon(app, file string) bool {
	base, ok := strings.CutSuffix(file, ".gif")
	if !ok {
		return false
	}
	if base == app {
		return true
	}
	rest, ok := strings.CutPrefix(base, app+"-")
	return ok && hash8.MatchString(rest)
}

// RunPath is the run file (§6.6).
const RunPath = "/pixie-run.json"

// DevPath is the boot options file (F6) and DevBackupPath its backup.
const (
	DevPath       = "/dev.json"
	DevBackupPath = "/dev.json.pixie-bak"
)

// Run phases.
const (
	PhaseStarting = "starting"
	PhaseRunning  = "running"
	PhaseStopping = "stopping"
)

// RunFile is the run state on the clock: an intent log written before the
// things it describes change. A nil *_before field is unknown and left
// alone on restore.
type RunFile struct {
	RunID          string  `json:"run_id"`
	Owner          string  `json:"owner"`
	Alive          string  `json:"alive"`
	Phase          string  `json:"phase"`
	BlocknBefore   *bool   `json:"blockn_before,omitempty"`
	CallbackBefore *string `json:"callback_before,omitempty"`
}

// ParseRunFile parses RunPath.
func ParseRunFile(data []byte) (RunFile, error) {
	var r RunFile
	if err := json.Unmarshal(data, &r); err != nil {
		return RunFile{}, fmt.Errorf("%s: %w", RunPath, err)
	}
	return r, nil
}

// Encode returns the run file.
func (r RunFile) Encode() []byte {
	data, _ := json.Marshal(r)
	return data
}

// IsPixieCallback reports whether a button callback URL is pixie's: its
// path starts with /b/.
func IsPixieCallback(u string) bool {
	p, err := url.Parse(u)
	return err == nil && p.Host != "" && strings.HasPrefix(p.Path, "/b/")
}
