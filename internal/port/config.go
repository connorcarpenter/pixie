package port

// RememberedClock is a clock in the config.
type RememberedClock struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	Host  string `json:"host"`
	Kind  Kind   `json:"kind"`
	Token string `json:"token,omitempty"`
}

// Config is pixie's user config (§5.5).
type Config struct {
	Clocks  []RememberedClock `json:"clocks"`
	Default string            `json:"default,omitempty"`
	Data    map[string]string `json:"data,omitempty"`
}

// Clock returns the remembered clock with the name, or nil.
func (c *Config) Clock(name string) *RememberedClock {
	for i := range c.Clocks {
		if c.Clocks[i].Name == name {
			return &c.Clocks[i]
		}
	}
	return nil
}

// ConfigStore loads and changes the config. Update reads, applies fn and
// saves under a lock; if fn fails nothing is saved.
type ConfigStore interface {
	Load() (Config, error)
	Update(fn func(*Config) error) error
}
