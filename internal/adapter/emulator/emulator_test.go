package emulator

import (
	"bufio"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/input"
)

func start(t *testing.T) *Emulator {
	t.Helper()
	e, err := Start("t<i>", "an approximation")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	return e
}

// stream opens /events and returns a function reading the next event.
func stream(t *testing.T, e *Emulator) func() (string, string) {
	t.Helper()
	resp, err := http.Get(e.URL() + "events")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	r := bufio.NewReader(resp.Body)
	return func() (string, string) {
		var name, data string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			line = strings.TrimRight(line, "\n")
			switch {
			case strings.HasPrefix(line, "event: "):
				name = line[7:]
			case strings.HasPrefix(line, "data: "):
				data = line[6:]
			case line == "" && name != "":
				return name, data
			}
		}
	}
}

func TestPageEscapesTitleAndShowsNote(t *testing.T) {
	e := start(t)
	resp, err := http.Get(e.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	bufio.NewReader(resp.Body).WriteTo(&sb)
	if !strings.Contains(sb.String(), "t&lt;i&gt;") || !strings.Contains(sb.String(), "an approximation") {
		t.Error("title not escaped or note missing")
	}
}

func TestSSEEmitsFramesSoundsAndLast(t *testing.T) {
	e := start(t)
	var f frame.Frame
	f.Set(1, 0, frame.RGB(255, 0, 16))
	e.Frame(f) // before the page connects: sent on connect
	next := stream(t, e)
	name, data := next()
	if name != "frame" || len(data) != 32*8*6 || data[:12] != "000000ff0010" {
		t.Fatalf("%s %.12s", name, data)
	}
	if st := <-e.Status(); !st.Waiting {
		t.Error("no Waiting")
	}
	if st := <-e.Status(); st.Waiting || st.Err != nil {
		t.Error("no Done")
	}
	e.Play("x:d=4,o=5,b=120:c")
	if name, data := next(); name != "sound" || data != "x:d=4,o=5,b=120:c" {
		t.Errorf("%s %s", name, data)
	}
	e.PlayAnim(gifcodec.Anim{W: 1, H: 1, DelayMs: []int{50}, Frames: [][]uint32{{0xabcdef}}})
	if name, data := next(); name != "anim" || !strings.Contains(data, `"abcdef"`) {
		t.Errorf("%s %s", name, data)
	}
}

func TestKeysProduceEdges(t *testing.T) {
	e := start(t)
	for body, code := range map[string]int{"right:1": 200, "up:1": 400, "left:2": 400} {
		resp, err := http.Post(e.URL()+"key", "text/plain", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != code {
			t.Errorf("%s: %d", body, resp.StatusCode)
		}
	}
	select {
	case ed := <-e.Raw():
		if ed != (input.Edge{Button: input.Right, Down: true}) {
			t.Errorf("%+v", ed)
		}
	case <-time.After(time.Second):
		t.Fatal("no edge")
	}
	if len(e.Raw()) != 0 {
		t.Error("bad keys made edges")
	}
	if r := <-e.Readings(); r != Fixed {
		t.Errorf("%+v", r)
	}
}
