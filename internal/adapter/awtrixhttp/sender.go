package awtrixhttp

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/awtrix"
	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/rtttl"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Sender timing (spec §6.2, §6.3, F14).
const (
	FrameEvery     = 125 * time.Millisecond // 8 fps cap
	KeepaliveAfter = time.Second
	SensorsEvery   = 10 * time.Second
	SensorsForce   = 30 * time.Second
	SoundGap       = 50 * time.Millisecond
	ResolveAfter   = 2 * time.Second
	FrameTimeout   = 2 * time.Second
	SoundTimeout   = 2 * time.Second
	SensorsTimeout = 2 * time.Second
	ControlTimeout = 5 * time.Second
	FrameSeconds   = 3 // a frame's notification duration
)

// Sender owns every request to one clock while a run is active (§6.3):
// one at a time, control first, then sound, frame, sensors, and a
// keepalive of the last frame. It implements port.Display, port.Sound
// and port.Sensors. Frame and Play never block.
type Sender struct {
	time port.Time
	log  port.Log
	// Resolve finds the clock again after pushes fail for ResolveAfter;
	// it returns the host to use. OnHost is told of a new host. Both may
	// be nil.
	resolve func(ctx context.Context) (string, error)
	onHost  func(host string)

	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	status chan port.FrameStatus
	reads  chan port.Reading
	done   chan struct{}

	mu        sync.Mutex
	t         Transport
	control   []*controlJob
	sound     string
	hasSound  bool
	soundFree time.Time
	frame     *frame.Frame
	last      *frame.Frame // newest frame pushed, for keepalives
	frameNext time.Time    // earliest next frame push
	lastOK    time.Time    // last successful frame push (or keepalive)
	lastPush  time.Time    // start of the last push attempt
	sensorAt  time.Time    // last sensor read
	failFrom  time.Time    // first failed push in a row; zero if working
	resolveAt time.Time    // last resolve attempt
}

type controlJob struct {
	ctx  context.Context
	req  awtrix.Request
	body []byte
	err  error
	done chan struct{}
}

var (
	_ port.Display = (*Sender)(nil)
	_ port.Sound   = (*Sender)(nil)
	_ port.Sensors = (*Sender)(nil)
)

// SenderOptions configures NewSender.
type SenderOptions struct {
	Time    port.Time
	Log     port.Log
	Resolve func(ctx context.Context) (string, error)
	OnHost  func(host string)
}

// NewSender starts the sender of c.
func (c *Clock) NewSender(o SenderOptions) *Sender {
	if o.Log == nil {
		o.Log = port.NopLog{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := o.Time.Now()
	s := &Sender{
		time: o.Time, log: o.Log, resolve: o.Resolve, onHost: o.OnHost,
		ctx: ctx, cancel: cancel,
		wake:   make(chan struct{}, 1),
		status: make(chan port.FrameStatus, 16),
		reads:  make(chan port.Reading, 1),
		done:   make(chan struct{}),
		t:      c.T,
		// The first sensor read is due at once.
		sensorAt: now.Add(-SensorsEvery),
	}
	go s.run()
	return s
}

// Frame queues f, replacing a queued frame (port.Display).
func (s *Sender) Frame(f frame.Frame) {
	s.mu.Lock()
	empty := s.frame == nil
	s.frame = &f
	s.mu.Unlock()
	if empty {
		s.report(port.FrameStatus{Waiting: true})
	}
	s.poke()
}

// Status reports frame delivery (port.Display).
func (s *Sender) Status() <-chan port.FrameStatus { return s.status }

// Play queues a melody, replacing one not yet sent (port.Sound).
func (s *Sender) Play(song string) {
	s.mu.Lock()
	s.sound, s.hasSound = song, true
	s.mu.Unlock()
	s.poke()
}

// Readings delivers sensor reads (port.Sensors).
func (s *Sender) Readings() <-chan port.Reading { return s.reads }

// Do sends a control request ahead of everything else and waits for it.
func (s *Sender) Do(ctx context.Context, r awtrix.Request) ([]byte, error) {
	j := &controlJob{ctx: ctx, req: r, done: make(chan struct{})}
	s.mu.Lock()
	s.control = append(s.control, j)
	s.mu.Unlock()
	s.poke()
	select {
	case <-j.done:
		return j.body, j.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		return nil, errors.New("sender stopped")
	}
}

// Host returns the host the sender is using.
func (s *Sender) Host() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.Base[len("http://"):]
}

// Stop stops sending, cancelling any request in flight, and waits (at
// most about 1 s) for the sender to end.
func (s *Sender) Stop() {
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(time.Second):
	}
}

func (s *Sender) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// report sends a frame status; the loop always drains it, so a full
// channel only drops what the loop would ignore anyway.
func (s *Sender) report(st port.FrameStatus) {
	select {
	case s.status <- st:
	default:
		s.log.Logf(port.Debug, "frame status dropped")
	}
}

type jobKind int

const (
	none jobKind = iota
	doControl
	doSound
	doFrame
	doKeepalive
	doSensors
)

// next picks the highest-priority job that is ready, or when to look again.
func (s *Sender) next(now time.Time) (jobKind, time.Time) {
	var wait time.Time
	later := func(t time.Time) {
		if wait.IsZero() || t.Before(wait) {
			wait = t
		}
	}
	if len(s.control) > 0 {
		return doControl, wait
	}
	if s.hasSound {
		if !now.Before(s.soundFree) {
			return doSound, wait
		}
		later(s.soundFree)
	}
	if s.frame != nil {
		if !now.Before(s.frameNext) {
			return doFrame, wait
		}
		later(s.frameNext)
	}
	if due := s.sensorAt.Add(SensorsEvery); !now.Before(due) && (s.frame == nil || !now.Before(s.sensorAt.Add(SensorsForce))) {
		return doSensors, wait
	} else if s.frame == nil {
		later(due)
	} else {
		later(s.sensorAt.Add(SensorsForce))
	}
	if s.last != nil && s.frame == nil {
		// 1 s after the last push, whether it worked or not: with no
		// failures that is 1 s after the last success (§6.3).
		due := s.lastPush.Add(KeepaliveAfter)
		if !now.Before(due) {
			return doKeepalive, wait
		}
		later(due)
	}
	return none, wait
}

func (s *Sender) run() {
	defer close(s.done)
	tm := s.time.NewTimer(time.Hour)
	defer tm.Stop()
	for {
		if s.ctx.Err() != nil {
			return
		}
		now := s.time.Now()
		s.mu.Lock()
		kind, wait := s.next(now)
		s.mu.Unlock()
		if kind != none {
			s.do(kind, now)
			continue
		}
		tm.Stop()
		if !wait.IsZero() {
			tm.Reset(max(0, wait.Sub(now)))
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
		case <-tm.C():
		}
	}
}

func (s *Sender) send(timeout time.Duration, r awtrix.Request) ([]byte, error) {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	s.mu.Lock()
	t := s.t
	s.mu.Unlock()
	return t.Do(ctx, r)
}

func (s *Sender) do(kind jobKind, now time.Time) {
	switch kind {
	case doControl:
		s.mu.Lock()
		j := s.control[0]
		s.control = s.control[1:]
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(s.ctx, ControlTimeout)
		stop := context.AfterFunc(j.ctx, cancel)
		s.mu.Lock()
		t := s.t
		s.mu.Unlock()
		j.body, j.err = t.Do(ctx, j.req)
		stop()
		cancel()
		close(j.done)
	case doSound:
		s.mu.Lock()
		song := s.sound
		s.hasSound = false
		s.mu.Unlock()
		_, err := s.send(SoundTimeout, awtrix.PlayRTTTL(song))
		if err != nil {
			s.log.Logf(port.Debug, "sound: %v", err)
		}
		ms := 0
		if p, perr := rtttl.Parse(song); perr == nil {
			ms = p.DurationMs()
		}
		s.mu.Lock()
		s.soundFree = s.time.Now().Add(time.Duration(ms)*time.Millisecond + SoundGap)
		s.mu.Unlock()
	case doFrame:
		s.mu.Lock()
		f := s.frame
		s.frameNext = now.Add(FrameEvery)
		s.mu.Unlock()
		err := s.push(*f)
		s.mu.Lock()
		latest := s.frame == f // no newer frame queued meanwhile
		if latest {
			s.frame = nil
		}
		s.last = f // keepalives re-send the newest frame, even a failed one
		s.mu.Unlock()
		if latest {
			s.report(port.FrameStatus{Err: err})
		}
	case doKeepalive:
		s.mu.Lock()
		f := s.last
		s.mu.Unlock()
		s.push(*f)
	case doSensors:
		s.mu.Lock()
		s.sensorAt = now
		s.mu.Unlock()
		body, err := s.send(SensorsTimeout, awtrix.GetStats())
		if err != nil {
			s.log.Logf(port.Debug, "sensors: %v", err)
			return
		}
		st, err := awtrix.ParseStats(body)
		if err != nil {
			return
		}
		r := port.Reading{Lux: int(st.Lux + 0.5)}
		if st.Temp != nil {
			r.TempC, r.HasTemp = int(*st.Temp+0.5), true
		}
		if st.Hum != nil {
			r.Humidity, r.HasHum = int(*st.Hum+0.5), true
		}
		select { // keep only the newest read
		case <-s.reads:
		default:
		}
		s.reads <- r
	}
}

// push sends f as a notification and tracks failures, re-resolving the
// clock after ResolveAfter of them.
func (s *Sender) push(f frame.Frame) error {
	r, err := FrameRequest(f)
	if err != nil {
		return err
	}
	start := s.time.Now()
	s.mu.Lock()
	s.lastPush = start
	s.mu.Unlock()
	_, err = s.send(FrameTimeout, r)
	now := s.time.Now()
	s.mu.Lock()
	if err == nil {
		s.lastOK, s.failFrom = start, time.Time{}
		s.mu.Unlock()
		return nil
	}
	if s.failFrom.IsZero() {
		s.failFrom = now
	}
	needResolve := s.resolve != nil && now.Sub(s.failFrom) >= ResolveAfter && now.Sub(s.resolveAt) >= ResolveAfter
	if needResolve {
		s.resolveAt = now
	}
	s.mu.Unlock()
	if needResolve {
		s.reResolve()
	}
	return err
}

func (s *Sender) reResolve() {
	ctx, cancel := context.WithTimeout(s.ctx, ControlTimeout)
	defer cancel()
	host, err := s.resolve(ctx)
	if err != nil {
		s.log.Logf(port.Debug, "finding the clock again: %v", err)
		return
	}
	s.mu.Lock()
	changed := "http://"+host != s.t.Base
	s.t.Base = "http://" + host
	s.mu.Unlock()
	if changed {
		s.log.Logf(port.Info, "the clock moved to %s", host)
		if s.onHost != nil {
			s.onHost(host)
		}
	}
}

// FrameRequest is a frame as a notification (§6.2): the whole screen as
// one bitmap, replacing any notification showing, for FrameSeconds, and
// shown even when the display is off. Frames never carry sound (F16).
func FrameRequest(f frame.Frame) (awtrix.Request, error) {
	return awtrix.Notify(awtrix.Notification{
		Draw:     []awtrix.DrawCmd{awtrix.Bitmap{X: 0, Y: 0, W: frame.W, H: frame.H, Pix: f.Bitmap()}},
		Stack:    awtrix.Bool(false),
		Duration: awtrix.Int(FrameSeconds),
		Wakeup:   true,
	})
}
