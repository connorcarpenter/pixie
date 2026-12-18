package buttons

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/input"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Listener limits (spec §6.4).
const (
	DefaultPort = 7311
	BufferEdges = 64
	MaxBody     = 64
	ReadTimeout = 2 * time.Second
)

// NewToken returns 128 random bits as hex, for a clock's callback path.
func NewToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// LocalIP returns this host's address on the route to clockHost
// ("ip" or "ip:port"). It "connects" a UDP socket, which sends nothing.
func LocalIP(clockHost string) (net.IP, error) {
	h := clockHost
	if host, _, err := net.SplitHostPort(clockHost); err == nil {
		h = host
	}
	c, err := net.Dial("udp", net.JoinHostPort(h, "80"))
	if err != nil {
		return nil, fmt.Errorf("finding the local address that reaches %s: %w", h, err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP, nil
}

// Listener receives the clock's button callbacks (§6.4) and answers
// liveness checks. It implements port.Input.
type Listener struct {
	token  string
	inst   string // per-process id in the alive URL: a new run never answers for a dead one
	srv    *http.Server
	ln     net.Listener
	raw    chan input.Edge
	resets chan struct{}
	log    port.Log

	mu    sync.Mutex
	clock string // the clock's IP; callbacks from elsewhere are refused
	seen  bool
	first chan struct{}
}

var _ port.Input = (*Listener)(nil)

// Listen binds addr ("ip:port") and serves callbacks for token from
// clockIP until Close.
func Listen(addr, token, clockIP string, log port.Log) (*Listener, error) {
	if log == nil {
		log = port.NopLog{}
	}
	inst, err := NewToken()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listening for buttons on %s: %w", addr, err)
	}
	l := &Listener{
		token: token, inst: inst, ln: ln, log: log, clock: clockIP,
		raw:    make(chan input.Edge, BufferEdges),
		resets: make(chan struct{}, 1),
		first:  make(chan struct{}),
	}
	l.srv = &http.Server{
		Handler:           l,
		ReadTimeout:       ReadTimeout,
		ReadHeaderTimeout: ReadTimeout,
		WriteTimeout:      ReadTimeout,
	}
	go l.srv.Serve(ln)
	return l, nil
}

// URL is the callback URL to install on the clock.
func (l *Listener) URL() string { return "http://" + l.ln.Addr().String() + "/b/" + l.token }

// AliveURL is the liveness URL recorded in the run file.
func (l *Listener) AliveURL() string { return l.URL() + "/alive/" + l.inst }

// SetClock updates the clock address callbacks must come from.
func (l *Listener) SetClock(ip string) {
	l.mu.Lock()
	l.clock = ip
	l.mu.Unlock()
}

// Raw delivers button edges (port.Input).
func (l *Listener) Raw() <-chan input.Edge { return l.raw }

// Resets fires when edges were dropped (port.Input).
func (l *Listener) Resets() <-chan struct{} { return l.resets }

// First is closed when the first callback arrives (the input check).
func (l *Listener) First() <-chan struct{} { return l.first }

// Close stops the listener.
func (l *Listener) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return l.srv.Shutdown(ctx)
}

func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	base := "/b/" + l.token
	switch {
	case r.Method == http.MethodGet && r.URL.Path == base+"/alive/"+l.inst:
		io.WriteString(w, "OK")
	case r.Method == http.MethodPost && r.URL.Path == base && l.fromClock(r):
		body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
		if err != nil || len(body) > MaxBody {
			http.Error(w, "bad body", http.StatusRequestEntityTooLarge)
			return
		}
		e, err := ParseEdge(string(body))
		if err != nil {
			l.log.Logf(port.Debug, "button callback: %v", err)
			http.Error(w, "bad edge", http.StatusBadRequest)
			return
		}
		l.edge(e)
		io.WriteString(w, "OK") // at once: the clock waits for this (F5)
	default:
		http.NotFound(w, r)
	}
}

func (l *Listener) fromClock(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a, b := net.ParseIP(host), net.ParseIP(l.clock)
	return a != nil && b != nil && a.Equal(b)
}

func (l *Listener) edge(e input.Edge) {
	l.mu.Lock()
	if !l.seen {
		l.seen = true
		close(l.first)
	}
	l.mu.Unlock()
	select {
	case l.raw <- e:
	default: // full: drop it, and the gesture state with it
		l.log.Logf(port.Debug, "button buffer full; edge dropped")
		select {
		case l.resets <- struct{}{}:
		default:
		}
	}
}

// ParseEdge parses a callback body: "button=left|middle|right&state=0|1"
// (F5). The firmware already swaps left and right when the screen is
// rotated (F20), so the names are as the user sees them.
func ParseEdge(body string) (input.Edge, error) {
	v, err := url.ParseQuery(strings.TrimSpace(body))
	if err != nil {
		return input.Edge{}, err
	}
	var e input.Edge
	switch v.Get("button") {
	case "left":
		e.Button = input.Left
	case "middle", "select":
		e.Button = input.Select
	case "right":
		e.Button = input.Right
	default:
		return e, fmt.Errorf("unknown button %q", v.Get("button"))
	}
	s, err := strconv.Atoi(v.Get("state"))
	if err != nil || s < 0 || s > 1 {
		return e, errors.New("bad state " + strconv.Quote(v.Get("state")))
	}
	e.Down = s == 1
	return e, nil
}
