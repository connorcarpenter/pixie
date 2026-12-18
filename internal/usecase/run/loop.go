package run

import (
	"context"
	"errors"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/appkit"
	"github.com/connorcarpenter/pixie/internal/core/tz"
	"github.com/connorcarpenter/pixie/internal/port"
)

// ErrClockLost ends a run whose frame pushes failed for LostAfterMs.
var ErrClockLost = errors.New("the clock stopped taking frames for 5 seconds")

// Loop drives a Machine with the runtime ports (spec §6.7). One goroutine
// runs the apps; it never blocks on the clock.
type Loop struct {
	Apps    *appkit.Registry
	Display port.Display
	Input   port.Input
	Sound   port.Sound
	Sensors port.Sensors // nil if the clock has none
	Config  port.ConfigStore
	Rand    port.Rand
	Time    port.Time
	Zone    tz.Zone // the clock's zone, for WallTime
	Log     port.Log
	Start   string // app to launch over the Desktop, or ""

	idle chan<- struct{} // tests: told each time the loop waits
}

// Run runs the apps until the user quits (nil), ctx ends (ctx.Err()), or
// the clock is lost (ErrClockLost). It does not restore the clock.
func (l *Loop) Run(ctx context.Context) error {
	start := l.Time.Now()
	ms := func() int64 { return l.Time.Now().Sub(start).Milliseconds() }
	m := NewMachine(Config{
		Apps:  l.Apps,
		Seed:  l.Rand.Uint64,
		Saved: l.saved,
		Wall: func(ms int64) appkit.WallTime {
			t := start.Add(time.Duration(ms) * time.Millisecond)
			local := t.UTC().Add(time.Duration(l.Zone.OffsetSeconds(t)) * time.Second)
			return appkit.WallTime{Hour: local.Hour(), Minute: local.Minute(), Second: local.Second()}
		},
	}, 0, l.Start)
	l.flush(m.Take())

	var readings <-chan port.Reading
	if l.Sensors != nil {
		readings = l.Sensors.Readings()
	}
	tm := l.Time.NewTimer(time.Hour)
	defer tm.Stop()
	for {
		switch {
		case m.Done():
			return nil
		case m.Lost():
			return ErrClockLost
		}
		tm.Stop()
		if at, ok := m.NextDeadline(); ok {
			tm.Reset(time.Duration(max(0, at-ms())) * time.Millisecond)
		}
		if l.idle != nil {
			select {
			case l.idle <- struct{}{}:
			case <-ctx.Done():
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-l.Input.Raw():
			m.Edge(e, ms())
		case <-l.Input.Resets():
			m.ResetInput()
		case s := <-l.Display.Status():
			if s.Waiting {
				m.FrameWaiting(ms())
			} else {
				m.FrameDone(ms(), s.Err)
			}
		case r := <-readings:
			m.Sensors(appkit.Sensors{Lux: r.Lux, TempC: r.TempC, Humidity: r.Humidity, HasTemp: r.HasTemp, HasHum: r.HasHum}, ms())
		case <-tm.C():
			m.Advance(ms())
		}
		l.flush(m.Take())
	}
}

// saved reads the config's data at each launch.
func (l *Loop) saved() map[string]string {
	c, err := l.Config.Load()
	if err != nil {
		l.Log.Logf(port.Warn, "reading saved app data: %v", err)
		return nil
	}
	return c.Data
}

// flush sends a Machine's output to the ports.
func (l *Loop) flush(out Out) {
	if out.Frame != nil {
		l.Display.Frame(*out.Frame)
	}
	for _, s := range out.Sounds {
		l.Sound.Play(s)
	}
	for _, s := range out.Stores {
		err := l.Config.Update(func(c *port.Config) error {
			if c.Data == nil {
				c.Data = map[string]string{}
			}
			c.Data[s.Key] = s.Value
			return nil
		})
		if err != nil {
			l.Log.Logf(port.Warn, "saving %s: %v", s.Key, err)
		}
	}
	for _, s := range out.Logs {
		l.Log.Logf(port.Info, "%s", s)
	}
}
