package discovery

import (
	"net/netip"
	"strings"
	"testing"
)

func TestHostsSkipNetworkAndBroadcast(t *testing.T) {
	got := Hosts([]netip.Prefix{netip.MustParsePrefix("192.168.0.16/30")})
	if strings.Join(got, ",") != "192.168.0.17,192.168.0.18" {
		t.Errorf("hosts = %v", got)
	}
	if n := len(Hosts([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")})); n != 254 {
		t.Errorf("%d hosts in a /24", n)
	}
}

func TestParseReply(t *testing.T) {
	from := netip.MustParseAddr("10.4.102.30")
	cases := map[string]Reply{
		"awtrix_0e3e64":      {"awtrix_0e3e64", "10.4.102.30"},
		"awtrix_0e3e64:8080": {"awtrix_0e3e64", "10.4.102.30:8080"},
		"clock:80\x00":       {"clock", "10.4.102.30"},
	}
	for in, want := range cases {
		if got, err := ParseReply([]byte(in), from); err != nil || got != want {
			t.Errorf("ParseReply(%q) = %+v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "x:0", "x:99999", "x:http"} {
		if _, err := ParseReply([]byte(bad), from); err == nil {
			t.Errorf("ParseReply(%q) accepted", bad)
		}
	}
	if string(Request()) != "FIND_AWTRIX" {
		t.Error("request bytes")
	}
}

func TestSubnetAndBroadcast(t *testing.T) {
	p, ok := Subnet24(netip.MustParseAddr("10.4.102.30"))
	if !ok || p.String() != "10.4.102.0/24" {
		t.Errorf("Subnet24 = %v", p)
	}
	if _, ok := Subnet24(netip.MustParseAddr("::1")); ok {
		t.Error("IPv6 subnet")
	}
	for in, want := range map[string]string{"10.4.102.30/24": "10.4.102.255", "192.168.1.5/22": "192.168.3.255", "10.0.0.1/32": "10.0.0.1"} {
		if b, ok := Broadcast(netip.MustParsePrefix(in)); !ok || b.String() != want {
			t.Errorf("Broadcast(%s) = %v", in, b)
		}
	}
}
