package discovery

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

// freeUDP returns a free UDP port on loopback.
func freeUDP(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

// responder answers FIND_AWTRIX on loopback like the firmware: to the
// sender's address, at replyPort.
func responder(t *testing.T, replyPort int, answer string) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		buf := make([]byte, 64)
		for {
			k, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if string(buf[:k]) == "FIND_AWTRIX" {
				c.WriteToUDP([]byte(answer), &net.UDPAddr{IP: from.IP, Port: replyPort})
			}
		}
	}()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func loopNet(t *testing.T) *Net {
	n := New(&porttest.Log{})
	n.ReplyPort = freeUDP(t)
	n.Targets = func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil }
	n.Wait = 300 * time.Millisecond
	return n
}

func TestBroadcastCollectsReplies(t *testing.T) {
	n := loopNet(t)
	n.RequestPort = responder(t, n.ReplyPort, "awtrix_0e3e64:8080")
	got, err := n.Broadcast(context.Background())
	if err != nil || !slices.Equal(got, []string{"127.0.0.1:8080"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestBroadcastSkipsWhenPortBusy(t *testing.T) {
	n := loopNet(t)
	busy, err := net.ListenUDP("udp4", &net.UDPAddr{Port: n.ReplyPort})
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	log := &porttest.Log{}
	n.Log = log
	got, err := n.Broadcast(context.Background())
	if err != nil || got != nil || len(log.Lines) != 1 || !strings.Contains(log.Lines[0], "skipping") {
		t.Fatalf("got %v, %v, log %v", got, err, log.Lines)
	}
}

func TestBroadcastStopsWithContext(t *testing.T) {
	n := loopNet(t)
	n.RequestPort = freeUDP(t)
	n.Wait = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	n.Broadcast(ctx)
	if time.Since(start) > 5*time.Second {
		t.Fatal("broadcast ignored the context")
	}
}

func TestScanReturnsHostsThatAnswerHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	n := New(nil)
	n.HostTimeout = time.Second
	got := n.probeAll(context.Background(), []string{"127.0.0.1:1", host, "127.0.0.1:2"})
	if !slices.Equal(got, []string{host}) {
		t.Fatalf("got %v", got)
	}
}

func TestScanUsesLocalNetworks(t *testing.T) {
	n := New(nil)
	n.Networks = func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("192.0.2.0/30")}, nil
	}
	var asked []string
	n.Workers = 1
	n.Probe = func(_ context.Context, h string) bool { asked = append(asked, h); return h == "192.0.2.2" }
	got, err := n.Scan(context.Background())
	if err != nil || !slices.Equal(got, []string{"192.0.2.2"}) || len(asked) != 2 {
		t.Fatalf("got %v, %v, asked %v", got, err, asked)
	}
}
