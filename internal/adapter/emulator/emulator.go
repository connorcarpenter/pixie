// Package emulator is a clock in the browser (spec §6.8): it serves a
// page that draws frames streamed over Server-Sent Events, turns key
// presses into button edges, plays RTTTL with Web Audio, and reports fixed
// sensor values. It implements port.Display, Input, Sound and Sensors, so
// apps run unchanged; it also plays whole GIFs (the old preview).
package emulator

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/port"
)

//go:embed page.html
var pageHTML string

var pageTmpl = template.Must(template.New("page").Parse(pageHTML))

// Fixed is the sensor reading the emulator reports.
var Fixed = port.Reading{Lux: 42, TempC: 21, HasTemp: true, Humidity: 45, HasHum: true}

type event struct{ name, data string }

// Emulator is one browser clock.
type Emulator struct {
	title  string
	note   string
	ln     net.Listener
	srv    *http.Server
	raw    chan input.Edge
	resets chan struct{}
	status chan port.FrameStatus
	reads  chan port.Reading

	mu      sync.Mutex
	clients map[chan event]struct{}
	last    *event // the newest frame or animation, for new pages
}

var (
	_ port.Display = (*Emulator)(nil)
	_ port.Input   = (*Emulator)(nil)
	_ port.Sound   = (*Emulator)(nil)
	_ port.Sensors = (*Emulator)(nil)
)

// Start serves the emulator on 127.0.0.1. note is shown under the clock
// (e.g. that a preview is an approximation).
func Start(title, note string) (*Emulator, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	e := &Emulator{
		title: title, note: note, ln: ln,
		raw:     make(chan input.Edge, 64),
		resets:  make(chan struct{}, 1),
		status:  make(chan port.FrameStatus, 16),
		reads:   make(chan port.Reading, 1),
		clients: map[chan event]struct{}{},
	}
	e.reads <- Fixed
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", e.page)
	mux.HandleFunc("GET /events", e.events)
	mux.HandleFunc("POST /key", e.key)
	e.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go e.srv.Serve(ln)
	return e, nil
}

// URL is the page address.
func (e *Emulator) URL() string { return "http://" + e.ln.Addr().String() + "/" }

// Close stops the server.
func (e *Emulator) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	e.mu.Lock()
	for c := range e.clients {
		close(c)
		delete(e.clients, c)
	}
	e.mu.Unlock()
	return e.srv.Shutdown(ctx)
}

// Frame shows f (port.Display). Delivery is immediate.
func (e *Emulator) Frame(f frame.Frame) {
	e.publish(event{"frame", hexPixels(f.Bitmap())}, true)
	e.report(port.FrameStatus{Waiting: true})
	e.report(port.FrameStatus{})
}

func (e *Emulator) report(s port.FrameStatus) {
	select {
	case e.status <- s:
	default:
	}
}

// Status reports frame delivery (port.Display).
func (e *Emulator) Status() <-chan port.FrameStatus { return e.status }

// Stop is a no-op (port.Display): nothing is ever in flight.
func (e *Emulator) Stop() {}

// Raw delivers key presses as button edges (port.Input).
func (e *Emulator) Raw() <-chan input.Edge { return e.raw }

// Resets fires when edges were dropped (port.Input).
func (e *Emulator) Resets() <-chan struct{} { return e.resets }

// Play plays a melody in the page (port.Sound).
func (e *Emulator) Play(song string) { e.publish(event{"sound", song}, false) }

// Readings reports Fixed once (port.Sensors).
func (e *Emulator) Readings() <-chan port.Reading { return e.reads }

// PlayAnim loops a whole animation in the page.
func (e *Emulator) PlayAnim(a gifcodec.Anim) error {
	frames := make([]string, len(a.Frames))
	for i, f := range a.Frames {
		frames[i] = hexPixels(f)
	}
	b, err := json.Marshal(struct {
		W      int      `json:"w"`
		H      int      `json:"h"`
		Delays []int    `json:"delays"`
		Frames []string `json:"frames"`
	}{a.W, a.H, a.DelayMs, frames})
	if err != nil {
		return err
	}
	e.publish(event{"anim", string(b)}, true)
	return nil
}

func hexPixels(px []uint32) string {
	var sb strings.Builder
	sb.Grow(len(px) * 6)
	for _, p := range px {
		fmt.Fprintf(&sb, "%06x", p&0xffffff)
	}
	return sb.String()
}

func (e *Emulator) publish(ev event, keep bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if keep {
		e.last = &ev
	}
	for c := range e.clients {
		select {
		case c <- ev:
		default: // a slow page skips frames
		}
	}
}

func (e *Emulator) page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pageTmpl.Execute(w, struct{ Title, Note string }{e.title, e.note})
}

func (e *Emulator) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	c := make(chan event, 16)
	e.mu.Lock()
	e.clients[c] = struct{}{}
	if e.last != nil {
		c <- *e.last
	}
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		if _, ok := e.clients[c]; ok {
			delete(e.clients, c)
		}
		e.mu.Unlock()
	}()
	io.WriteString(w, ": hello\n\n")
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-c:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.name, ev.data)
			fl.Flush()
		}
	}
}

func (e *Emulator) key(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64))
	ed, err := parseKey(string(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	select {
	case e.raw <- ed:
	default:
		select {
		case e.resets <- struct{}{}:
		default:
		}
	}
	io.WriteString(w, "OK")
}

// parseKey parses "left|select|right:0|1".
func parseKey(s string) (input.Edge, error) {
	name, state, ok := strings.Cut(strings.TrimSpace(s), ":")
	var ed input.Edge
	switch name {
	case "left":
		ed.Button = input.Left
	case "select":
		ed.Button = input.Select
	case "right":
		ed.Button = input.Right
	default:
		return ed, fmt.Errorf("unknown button %q", name)
	}
	if !ok || (state != "0" && state != "1") {
		return ed, fmt.Errorf("bad state %q", state)
	}
	ed.Down = state == "1"
	return ed, nil
}
