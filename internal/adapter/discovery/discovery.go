// Package discovery finds clock candidates on the local network: the
// AWTRIX FIND_AWTRIX broadcast (F12) and the /24 HTTP scan. It implements
// port.Discoverer; identifying the candidates is the use case's job.
package discovery

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	core "github.com/connorcarpenter/pixie/internal/core/discovery"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Net is the port.Discoverer of this computer. Tests replace the fields.
type Net struct {
	// Networks returns the /24 networks of the physical IPv4 interfaces.
	Networks func() ([]netip.Prefix, error)
	// RequestPort and ReplyPort are the broadcast ports.
	RequestPort, ReplyPort int
	// Targets returns where the broadcast goes; default: the broadcast
	// address of every network.
	Targets func() ([]netip.Addr, error)
	Wait    time.Duration // how long replies are collected
	// Probe reports whether host answers HTTP.
	Probe       func(ctx context.Context, host string) bool
	Workers     int
	HostTimeout time.Duration
	Log         port.Log
}

var _ port.Discoverer = (*Net)(nil)

// New returns the Discoverer of this computer.
func New(log port.Log) *Net {
	n := &Net{
		Networks:    LocalNetworks,
		RequestPort: core.RequestPort,
		ReplyPort:   core.ReplyPort,
		Wait:        time.Second,
		Workers:     64,
		HostTimeout: 2 * time.Second,
		Log:         log,
	}
	n.Probe = answersHTTP
	n.Targets = func() ([]netip.Addr, error) {
		nets, err := n.Networks()
		if err != nil {
			return nil, err
		}
		var out []netip.Addr
		for _, p := range nets {
			if b, ok := core.Broadcast(p); ok {
				out = append(out, b)
			}
		}
		return out, nil
	}
	return n
}

// skipped are name prefixes of virtual interfaces.
var skipped = []string{"docker", "br-", "veth", "virbr", "tailscale", "lo", "vboxnet"}

// LocalNetworks returns the /24 networks of the IPv4 addresses on the
// physical interfaces that are up.
func LocalNetworks() ([]netip.Prefix, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	seen := map[netip.Prefix]bool{}
	var out []netip.Prefix
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		skip := false
		for _, p := range skipped {
			skip = skip || strings.HasPrefix(ifc.Name, p)
		}
		if skip {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			addr, ok := netip.AddrFromSlice(ipnet.IP)
			if !ok {
				continue
			}
			if p, ok := core.Subnet24(addr.Unmap()); ok && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// Broadcast sends FIND_AWTRIX and returns the addresses that answered,
// sorted. If the reply port is busy it logs that and returns none.
func (n *Net) Broadcast(ctx context.Context) ([]string, error) {
	targets, err := n.Targets()
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: n.ReplyPort})
	if err != nil {
		n.logf(port.Debug, "discovery: cannot listen on UDP %d (%v); skipping the broadcast", n.ReplyPort, err)
		return nil, nil
	}
	defer conn.Close()
	for _, t := range targets {
		dst := net.UDPAddrFromAddrPort(netip.AddrPortFrom(t, uint16(n.RequestPort)))
		if _, err := conn.WriteToUDP(core.Request(), dst); err != nil {
			n.logf(port.Debug, "discovery: send to %s: %v", dst, err)
		}
	}
	deadline := time.Now().Add(n.Wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetReadDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { conn.SetReadDeadline(time.Now()) })
	defer stop()
	seen := map[string]bool{}
	var out []string
	buf := make([]byte, 512)
	for {
		k, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			return out, err
		}
		r, err := core.ParseReply(buf[:k], from.Addr())
		if err != nil {
			n.logf(port.Debug, "discovery: %v", err)
			continue
		}
		if !seen[r.Addr] {
			seen[r.Addr] = true
			out = append(out, r.Addr)
		}
	}
	sort.Strings(out)
	return out, ctx.Err()
}

// Scan probes every host of the local /24 networks in parallel and
// returns those that answered HTTP, sorted.
func (n *Net) Scan(ctx context.Context) ([]string, error) {
	nets, err := n.Networks()
	if err != nil {
		return nil, err
	}
	return n.probeAll(ctx, core.Hosts(nets)), nil
}

func (n *Net) probeAll(ctx context.Context, hosts []string) []string {
	work := make(chan string)
	var (
		mu    sync.Mutex
		found []string
		wg    sync.WaitGroup
	)
	for range max(n.Workers, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for h := range work {
				hctx, cancel := context.WithTimeout(ctx, n.HostTimeout)
				ok := n.Probe(hctx, h)
				cancel()
				if ok {
					mu.Lock()
					found = append(found, h)
					mu.Unlock()
				}
			}
		}()
	}
feed:
	for _, h := range hosts {
		select {
		case work <- h:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()
	sort.Strings(found)
	return found
}

func (n *Net) logf(l port.Level, format string, args ...any) {
	if n.Log != nil {
		n.Log.Logf(l, format, args...)
	}
}

// answersHTTP reports whether host answers GET / with any status.
func answersHTTP(ctx context.Context, host string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+host+"/", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}
