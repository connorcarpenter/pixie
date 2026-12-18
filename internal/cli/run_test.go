package cli

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp/awtrixtest"
	"github.com/connorcarpenter/pixie/internal/adapter/stockhttp/stocktest"
)

func TestRunUnknownApp(t *testing.T) {
	f := testApp(t, "")
	if err := run(f.App, "run", "pong"); err == nil || !strings.Contains(err.Error(), "snake") {
		t.Errorf("err = %v", err)
	}
}

func TestRunResetWithNothingChangesNothing(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "run", "--reset", "--ip", c.Host()); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	if !strings.Contains(f.out.String(), "Nothing to reset") {
		t.Errorf("out = %s", f.out)
	}
	for _, call := range c.CallList() {
		if !strings.HasPrefix(call, "GET") {
			t.Errorf("changed the clock: %s", call)
		}
	}
}

func TestRunNoTerminalNeedsYes(t *testing.T) {
	c := awtrixtest.NewAwtrix()
	defer c.Close()
	f := testApp(t, "")
	f.App.Interactive = false
	err := run(f.App, "run", "--ip", c.Host(), "--listen", "0")
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v", err)
	}
	for _, call := range c.CallList() {
		if !strings.HasPrefix(call, "GET") {
			t.Errorf("changed the clock: %s", call)
		}
	}
}

func TestRunRefusesStockClock(t *testing.T) {
	c := stocktest.NewStock()
	defer c.Close()
	f := testApp(t, "")
	if err := run(f.App, "run", "--ip", c.Host()); err == nil || !strings.Contains(err.Error(), "flash --awtrix3") {
		t.Errorf("err = %v", err)
	}
}

func TestRunEmulatorQuitsFromDesktop(t *testing.T) {
	f := testApp(t, "")
	done := make(chan error, 1)
	f.OpenBrowser = func(url string) error {
		go func() {
			// Desktop: Left wraps to Quit (the last item); tap Select.
			for _, k := range []string{"left:1", "left:0", "select:1", "select:0"} {
				resp, err := http.Post(url+"key", "text/plain", strings.NewReader(k))
				if err != nil {
					done <- err
					return
				}
				resp.Body.Close()
			}
			done <- nil
		}()
		return nil
	}
	errc := make(chan error, 1)
	go func() { errc <- run(f.App, "run", "--emulator") }()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not quit")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
