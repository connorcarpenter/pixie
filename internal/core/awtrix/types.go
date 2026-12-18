// Package awtrix is the AWTRIX 3 HTTP protocol as data: typed documents,
// request builders, parsers, and the pure decisions pixie makes about the
// only-app manifest and run state (spec §5.1, §5.2, §6.6). It does no IO.
package awtrix

import (
	"encoding/json"
	"fmt"
	"maps"
)

// Settings is the /api/settings document. Fields pixie uses are typed;
// every other key is kept in Extra, so a read-modify-write keeps settings
// pixie does not know. Nil pointers are not sent.
type Settings struct {
	ATRANS  *bool   `json:"ATRANS,omitempty"`
	TIM     *bool   `json:"TIM,omitempty"`
	DAT     *bool   `json:"DAT,omitempty"`
	HUM     *bool   `json:"HUM,omitempty"`
	TEMP    *bool   `json:"TEMP,omitempty"`
	BAT     *bool   `json:"BAT,omitempty"`
	BLOCKN  *bool   `json:"BLOCKN,omitempty"`
	TMODE   *int    `json:"TMODE,omitempty"`
	TFORMAT *string `json:"TFORMAT,omitempty"`
	DFORMAT *string `json:"DFORMAT,omitempty"`
	CEL     *bool   `json:"CEL,omitempty"`
	SOM     *bool   `json:"SOM,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

type settingsFields Settings

// MarshalJSON writes the typed fields and the Extra keys; a typed field
// wins over an Extra key of the same name.
func (s Settings) MarshalJSON() ([]byte, error) {
	return mergeExtra(settingsFields(s), s.Extra)
}

// UnmarshalJSON reads the typed fields and keeps all other keys in Extra.
func (s *Settings) UnmarshalJSON(data []byte) error {
	var f settingsFields
	extra, err := splitExtra(data, &f)
	if err != nil {
		return err
	}
	*s = Settings(f)
	s.Extra = extra
	return nil
}

// DevConfig is the /dev.json document (boot-time options, F6). Unknown
// keys are kept in Extra.
type DevConfig struct {
	ButtonCallback *string `json:"button_callback,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

type devFields DevConfig

// MarshalJSON writes the typed fields and the Extra keys.
func (d DevConfig) MarshalJSON() ([]byte, error) { return mergeExtra(devFields(d), d.Extra) }

// UnmarshalJSON reads the typed fields and keeps all other keys in Extra.
func (d *DevConfig) UnmarshalJSON(data []byte) error {
	var f devFields
	extra, err := splitExtra(data, &f)
	if err != nil {
		return err
	}
	*d = DevConfig(f)
	d.Extra = extra
	return nil
}

// splitExtra decodes data into known and returns the keys that known did
// not take.
func splitExtra(data []byte, known any) (map[string]json.RawMessage, error) {
	if err := json.Unmarshal(data, known); err != nil {
		return nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	taken, err := keys(known)
	if err != nil {
		return nil, err
	}
	for k := range taken {
		delete(all, k)
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all, nil
}

// mergeExtra encodes known and adds the extra keys it does not set.
func mergeExtra(known any, extra map[string]json.RawMessage) ([]byte, error) {
	out, err := keys(known)
	if err != nil {
		return nil, err
	}
	for k, v := range extra {
		if _, ok := out[k]; !ok {
			out[k] = v
		}
	}
	return json.Marshal(out)
}

// keys returns the members that v encodes to.
func keys(v any) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	return m, nil
}

// BuiltinApps are the settings that turn the built-in apps on or off (F10).
var BuiltinApps = []string{"TIM", "DAT", "HUM", "TEMP", "BAT"}

// builtin returns the pointer of a built-in app toggle.
func (s *Settings) builtin(name string) **bool {
	switch name {
	case "TIM":
		return &s.TIM
	case "DAT":
		return &s.DAT
	case "HUM":
		return &s.HUM
	case "TEMP":
		return &s.TEMP
	case "BAT":
		return &s.BAT
	}
	panic("awtrix: unknown built-in app " + name)
}

// AppSettings returns settings that turn app rotation and the built-in
// apps on or off, and nothing else.
func AppSettings(on bool) Settings {
	s := Settings{ATRANS: ptr(on)}
	for _, k := range BuiltinApps {
		*s.builtin(k) = ptr(on)
	}
	return s
}

func ptr[T any](v T) *T { return &v }

// Clone returns a copy of s that shares no pointers with it.
func (s Settings) Clone() Settings {
	c := s
	for _, p := range []**bool{&c.ATRANS, &c.TIM, &c.DAT, &c.HUM, &c.TEMP, &c.BAT, &c.BLOCKN, &c.CEL, &c.SOM} {
		if *p != nil {
			*p = ptr(**p)
		}
	}
	if c.TMODE != nil {
		c.TMODE = ptr(*c.TMODE)
	}
	if c.TFORMAT != nil {
		c.TFORMAT = ptr(*c.TFORMAT)
	}
	if c.DFORMAT != nil {
		c.DFORMAT = ptr(*c.DFORMAT)
	}
	c.Extra = maps.Clone(s.Extra)
	return c
}

// Stats is the part of /api/stats that pixie uses (F4). Temp and Hum are
// absent while sensor reading is off.
type Stats struct {
	Version string   `json:"version"`
	App     string   `json:"app"`
	IP      string   `json:"ip_address"`
	UID     string   `json:"uid"`
	Battery int      `json:"bat"`
	Signal  int      `json:"wifi_signal"`
	Uptime  int64    `json:"uptime"`
	RAM     int      `json:"ram"`
	Lux     float64  `json:"lux"`
	Bri     int      `json:"bri"`
	Temp    *float64 `json:"temp,omitempty"`
	Hum     *float64 `json:"hum,omitempty"`
	Matrix  *bool    `json:"matrix,omitempty"`
}

// ParseStats parses a /api/stats body.
func ParseStats(data []byte) (Stats, error) {
	var s Stats
	if err := json.Unmarshal(data, &s); err != nil {
		return Stats{}, fmt.Errorf("read /api/stats: %w", err)
	}
	return s, nil
}

// ParseSettings parses a /api/settings body.
func ParseSettings(data []byte) (Settings, error) {
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, fmt.Errorf("read /api/settings: %w", err)
	}
	return s, nil
}

// ParseDevConfig parses /dev.json. A nil body (the file is absent) is an
// empty document.
func ParseDevConfig(data []byte) (DevConfig, error) {
	if data == nil {
		return DevConfig{}, nil
	}
	var d DevConfig
	if err := json.Unmarshal(data, &d); err != nil {
		return DevConfig{}, fmt.Errorf("read /dev.json: %w", err)
	}
	return d, nil
}

// TimeConfig is /DoNotTouch.json: the time zone and NTP server (and every
// other key, kept in Extra).
type TimeConfig struct {
	Timezone *string `json:"Timezone,omitempty"`
	NTP      *string `json:"NTP Server,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

type timeFields TimeConfig

// MarshalJSON writes the typed fields and the Extra keys.
func (t TimeConfig) MarshalJSON() ([]byte, error) { return mergeExtra(timeFields(t), t.Extra) }

// UnmarshalJSON reads the typed fields and keeps all other keys in Extra.
func (t *TimeConfig) UnmarshalJSON(data []byte) error {
	var f timeFields
	extra, err := splitExtra(data, &f)
	if err != nil {
		return err
	}
	*t = TimeConfig(f)
	t.Extra = extra
	return nil
}

// ParseTimeConfig parses /DoNotTouch.json.
func ParseTimeConfig(data []byte) (TimeConfig, error) {
	var t TimeConfig
	if err := json.Unmarshal(data, &t); err != nil {
		return TimeConfig{}, fmt.Errorf("read /DoNotTouch.json: %w", err)
	}
	return t, nil
}
