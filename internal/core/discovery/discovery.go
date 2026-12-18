// Package discovery is the AWTRIX 3 UDP discovery protocol (F12) and the
// /24 host enumeration of the HTTP scan. It does no IO.
package discovery

import (
	"bytes"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Ports of the discovery protocol: the request goes to RequestPort, the
// clock answers to the sender's ReplyPort.
const (
	RequestPort = 4210
	ReplyPort   = 4211
)

// Request is the datagram that makes AWTRIX clocks answer.
func Request() []byte { return []byte("FIND_AWTRIX") }

// Reply is an answer from a clock.
type Reply struct {
	Hostname string
	Addr     string // host:port to use for HTTP, or the bare IP for port 80
}

// ParseReply parses a reply datagram from the source address from: the
// clock's HOSTNAME, or HOSTNAME:PORT when its web port is not 80.
func ParseReply(data []byte, from netip.Addr) (Reply, error) {
	s := string(bytes.TrimRight(data, "\x00\r\n"))
	if s == "" || !from.IsValid() {
		return Reply{}, fmt.Errorf("empty discovery reply")
	}
	name, port := s, ""
	if i := strings.LastIndexByte(s, ':'); i >= 0 {
		p, err := strconv.Atoi(s[i+1:])
		if err != nil || p <= 0 || p > 65535 {
			return Reply{}, fmt.Errorf("bad port in discovery reply %q", s)
		}
		name, port = s[:i], s[i+1:]
	}
	addr := from.Unmap().String()
	if port != "" && port != "80" {
		addr = netip.AddrPortFrom(from.Unmap(), uint16(mustAtoi(port))).String()
	}
	return Reply{Hostname: name, Addr: addr}, nil
}

func mustAtoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// Subnet24 returns the /24 network of an IPv4 address.
func Subnet24(a netip.Addr) (netip.Prefix, bool) {
	a = a.Unmap()
	if !a.Is4() {
		return netip.Prefix{}, false
	}
	p, _ := a.Prefix(24)
	return p, true
}

// Hosts returns every host address of the subnets, without the network
// and broadcast addresses.
func Hosts(subnets []netip.Prefix) []string {
	var hosts []string
	for _, p := range subnets {
		for a := p.Masked().Addr().Next(); p.Contains(a.Next()); a = a.Next() {
			hosts = append(hosts, a.String())
		}
	}
	return hosts
}

// Broadcast returns the broadcast address of an IPv4 prefix.
func Broadcast(p netip.Prefix) (netip.Addr, bool) {
	if !p.Addr().Is4() {
		return netip.Addr{}, false
	}
	b := p.Masked().Addr().As4()
	host := uint32(1)<<(32-p.Bits()) - 1
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]) | host
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}), true
}
