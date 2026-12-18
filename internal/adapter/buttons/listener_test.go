package buttons

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/input"
)

func listen(t *testing.T, clock string) *Listener {
	t.Helper()
	l, err := Listen("127.0.0.1:0", "tok", clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func post(t *testing.T, url, body string) int {
	t.Helper()
	resp, err := http.Post(url, "application/x-www-form-urlencoded", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestParseEdge(t *testing.T) {
	for body, want := range map[string]input.Edge{
		"button=left&state=1":   {Button: input.Left, Down: true},
		"button=middle&state=0": {Button: input.Select},
		"button=right&state=1":  {Button: input.Right, Down: true},
	} {
		if got, err := ParseEdge(body); err != nil || got != want {
			t.Errorf("%q: %+v %v", body, got, err)
		}
	}
	for _, bad := range []string{"", "button=up&state=1", "button=left&state=2", "button=left"} {
		if _, err := ParseEdge(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestCallbackDeliversEdgeAndFirst(t *testing.T) {
	l := listen(t, "127.0.0.1")
	if code := post(t, l.URL(), "button=left&state=1"); code != 200 {
		t.Fatal(code)
	}
	select {
	case e := <-l.Raw():
		if e != (input.Edge{Button: input.Left, Down: true}) {
			t.Errorf("%+v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("no edge")
	}
	select {
	case <-l.First():
	default:
		t.Error("First not closed")
	}
}

func TestRefusesOthers(t *testing.T) {
	l := listen(t, "10.9.9.9") // not us
	if code := post(t, l.URL(), "button=left&state=1"); code != 404 {
		t.Errorf("wrong source: %d", code)
	}
	l.SetClock("127.0.0.1")
	if code := post(t, l.URL()+"x", "button=left&state=1"); code != 404 {
		t.Errorf("wrong token: %d", code)
	}
	if code := post(t, l.URL(), strings.Repeat("a", 65)); code != 413 {
		t.Errorf("long body: %d", code)
	}
	resp, err := http.Get(l.URL())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("GET callback: %d", resp.StatusCode)
	}
	if len(l.Raw()) != 0 {
		t.Error("edge leaked")
	}
}

func TestAliveFromAnyone(t *testing.T) {
	l := listen(t, "10.9.9.9")
	if !NewLiveCheck().Alive(t.Context(), l.AliveURL()) {
		t.Error("not alive")
	}
}

func TestOverflowDropsAndResets(t *testing.T) {
	l := listen(t, "127.0.0.1")
	for range BufferEdges + 1 {
		if code := post(t, l.URL(), "button=right&state=1"); code != 200 {
			t.Fatal(code)
		}
	}
	if len(l.Raw()) != BufferEdges {
		t.Errorf("%d edges buffered", len(l.Raw()))
	}
	select {
	case <-l.Resets():
	default:
		t.Error("no reset")
	}
}

func TestLocalIPAndToken(t *testing.T) {
	ip, err := LocalIP("127.0.0.1:8080")
	if err != nil || !ip.IsLoopback() {
		t.Errorf("%v %v", ip, err)
	}
	a, _ := NewToken()
	b, _ := NewToken()
	if len(a) != 32 || a == b {
		t.Errorf("tokens %q %q", a, b)
	}
}

func TestAliveIsPerListener(t *testing.T) {
	a, b := listen(t, "10.9.9.9"), listen(t, "10.9.9.9")
	// The dead run's alive path, asked of a new listener (same token).
	old := strings.Replace(a.AliveURL(), a.URL(), b.URL(), 1)
	if old == b.AliveURL() {
		t.Fatal("two listeners share an alive path")
	}
	if NewLiveCheck().Alive(t.Context(), old) {
		t.Error("a new listener answered for the old run's alive URL")
	}
}
