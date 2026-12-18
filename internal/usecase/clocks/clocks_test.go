package clocks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
)

func awtrix(host, id string) *porttest.Clock {
	return &porttest.Clock{Info_: port.ClockInfo{Kind: port.KindAwtrix, Host: host, ID: id, Name: id, Version: "0.98"}}
}

func stockAt(host string) porttest.StockClock {
	return porttest.StockClock{C: &porttest.Clock{Info_: port.ClockInfo{Kind: port.KindStock, Host: host, Version: "1.0"}}}
}

type rig struct {
	r    Resolver
	disc *porttest.Discoverer
	cfg  *porttest.Config
}

func newRig(o porttest.Opener, cfg port.Config) *rig {
	d := &porttest.Discoverer{}
	c := &porttest.Config{C: cfg}
	return &rig{r: Resolver{Opener: o, Disc: d, Config: c}, disc: d, cfg: c}
}

var remembered = port.Config{
	Clocks:  []port.RememberedClock{{ID: "awtrix_1", Name: "kitchen", Host: "10.0.0.5", Kind: port.KindAwtrix}},
	Default: "kitchen",
}

func TestIPIsUsedAsIsAndNeverRemembered(t *testing.T) {
	g := newRig(porttest.Opener{"10.0.0.9": awtrix("10.0.0.9", "awtrix_9")}, remembered)
	f, err := g.r.Resolve(context.Background(), Request{Host: "10.0.0.9"})
	if err != nil || f.Info.ID != "awtrix_9" || f.Remember {
		t.Fatalf("f = %+v, err = %v", f, err)
	}
	if err := g.r.Commit(f); err != nil || g.cfg.C.Default != "kitchen" || len(g.cfg.C.Clocks) != 1 {
		t.Errorf("config changed: %+v", g.cfg.C)
	}
	if g.disc.Broadcasts+g.disc.Scans != 0 {
		t.Error("searched despite --ip")
	}
}

func TestIPWithWrongFirmwareFails(t *testing.T) {
	g := newRig(porttest.Opener{"10.0.0.9": stockAt("10.0.0.9")}, port.Config{})
	_, err := g.r.Resolve(context.Background(), Request{Host: "10.0.0.9", Want: port.KindAwtrix})
	if err == nil || !strings.Contains(err.Error(), "runs stock firmware") {
		t.Fatalf("err = %v", err)
	}
}

func TestDefaultClockAnsweringWithItsIDIsUsed(t *testing.T) {
	g := newRig(porttest.Opener{"10.0.0.5": awtrix("10.0.0.5", "awtrix_1")}, remembered)
	f, err := g.r.Resolve(context.Background(), Request{})
	if err != nil || f.Info.ID != "awtrix_1" || !f.Remember {
		t.Fatalf("f = %+v, err = %v", f, err)
	}
	if g.disc.Broadcasts+g.disc.Scans != 0 {
		t.Error("searched although the default answered")
	}
}

func TestOtherClockAtDefaultAddressIsNotTheDefault(t *testing.T) {
	g := newRig(porttest.Opener{
		"10.0.0.5": awtrix("10.0.0.5", "awtrix_other"),
		"10.0.0.7": awtrix("10.0.0.7", "awtrix_1"),
	}, remembered)
	g.disc.Replies = []string{"10.0.0.7"}
	f, err := g.r.Resolve(context.Background(), Request{Clock: "kitchen"})
	if err != nil || f.Info.Host != "10.0.0.7" {
		t.Fatalf("f = %+v, err = %v", f, err)
	}
	if g.cfg.C.Clocks[0].Host != "10.0.0.7" {
		t.Errorf("moved clock not updated: %+v", g.cfg.C.Clocks)
	}
	if g.disc.Scans != 0 {
		t.Error("scanned although the broadcast found the clock")
	}
}

func TestUnknownClockNameFails(t *testing.T) {
	g := newRig(porttest.Opener{}, remembered)
	if _, err := g.r.Resolve(context.Background(), Request{Clock: "attic"}); err == nil {
		t.Fatal("unknown --clock accepted")
	}
}

func TestNamedClockNotFoundFailsEvenWhenOthersAnswer(t *testing.T) {
	g := newRig(porttest.Opener{"10.0.0.8": awtrix("10.0.0.8", "awtrix_8")}, remembered)
	g.disc.Replies = []string{"10.0.0.8"}
	_, err := g.r.Resolve(context.Background(), Request{Clock: "kitchen"})
	if err == nil || !strings.Contains(err.Error(), "kitchen not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestScanIsTheFallbackAndFindsStockClocks(t *testing.T) {
	g := newRig(porttest.Opener{"10.0.0.3": stockAt("10.0.0.3")}, port.Config{})
	g.disc.Hosts = []string{"10.0.0.3", "10.0.0.4"} // .4 answers HTTP but is no clock
	f, err := g.r.Resolve(context.Background(), Request{})
	if err != nil || f.Info.Kind != port.KindStock || g.disc.Scans != 1 {
		t.Fatalf("f = %+v, err = %v, scans %d", f, err, g.disc.Scans)
	}
	if err := g.r.Commit(f); err != nil {
		t.Fatal(err)
	}
	if g.cfg.C.Default != "10.0.0.3" || g.cfg.C.Clocks[0].Kind != port.KindStock {
		t.Errorf("config = %+v", g.cfg.C)
	}
}

func TestNoClockAndWrongFirmwareMessages(t *testing.T) {
	g := newRig(porttest.Opener{}, port.Config{})
	if _, err := g.r.Resolve(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "--ip") {
		t.Errorf("err = %v", err)
	}
	g = newRig(porttest.Opener{"10.0.0.3": stockAt("10.0.0.3")}, port.Config{})
	g.disc.Replies = []string{"10.0.0.3"}
	_, err := g.r.Resolve(context.Background(), Request{Want: port.KindAwtrix})
	if err == nil || !strings.Contains(err.Error(), "no clock with awtrix3 firmware found; found: 10.0.0.3") {
		t.Errorf("err = %v", err)
	}
}

func TestSeveralClocksAskOrFail(t *testing.T) {
	o := porttest.Opener{"10.0.0.2": awtrix("10.0.0.2", "awtrix_2"), "10.0.0.1": awtrix("10.0.0.1", "awtrix_1b")}
	g := newRig(o, port.Config{})
	g.disc.Replies = []string{"10.0.0.2", "10.0.0.1", "10.0.0.2"}
	_, err := g.r.Resolve(context.Background(), Request{})
	if !errors.Is(err, ErrNoChoice) || !strings.Contains(err.Error(), "1) 10.0.0.1") {
		t.Fatalf("err = %v", err)
	}
	var shown []port.ClockInfo
	g.r.Choose = func(f []port.ClockInfo) (int, error) { shown = f; return 1, nil }
	f, err := g.r.Resolve(context.Background(), Request{})
	if err != nil || f.Info.Host != "10.0.0.2" || len(shown) != 2 {
		t.Fatalf("f = %+v, err = %v, shown %d", f, err, len(shown))
	}
}

func TestCommitMakesDefaultAndKeepsNamesUnique(t *testing.T) {
	cfg := port.Config{Clocks: []port.RememberedClock{{Name: "awtrix_2", Host: "10.0.0.9", Kind: port.KindStock}}}
	g := newRig(porttest.Opener{}, cfg)
	f := Found{Info: port.ClockInfo{Kind: port.KindAwtrix, Host: "10.0.0.2", ID: "awtrix_2"}, Remember: true}
	if err := g.r.Commit(f); err != nil {
		t.Fatal(err)
	}
	if len(g.cfg.C.Clocks) != 2 || g.cfg.C.Default != "awtrix_2-2" {
		t.Fatalf("config = %+v", g.cfg.C)
	}
	f.Info.Host = "10.0.0.3"
	if err := g.r.Commit(f); err != nil || len(g.cfg.C.Clocks) != 2 || g.cfg.C.Clocks[1].Host != "10.0.0.3" {
		t.Fatalf("second commit: %+v, %v", g.cfg.C, err)
	}
}

func TestForgetAndRename(t *testing.T) {
	c := &porttest.Config{C: remembered}
	if err := Rename(c, "kitchen", "hall"); err != nil || c.C.Default != "hall" {
		t.Fatalf("rename: %+v, %v", c.C, err)
	}
	if err := Rename(c, "kitchen", "x"); err == nil {
		t.Error("renamed a missing clock")
	}
	if err := Forget(c, "hall"); err != nil || len(c.C.Clocks) != 0 || c.C.Default != "" {
		t.Fatalf("forget: %+v, %v", c.C, err)
	}
}
