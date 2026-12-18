package doctor

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie/internal/core/health"
	"github.com/connorcarpenter/pixie/internal/port"
	"github.com/connorcarpenter/pixie/internal/port/porttest"
	"github.com/connorcarpenter/pixie/internal/usecase/clocks"
)

func clock(host string, kind port.Kind, version string) *porttest.Clock {
	return &porttest.Clock{Info_: port.ClockInfo{Host: host, Kind: kind, Version: version}}
}

func testEnv(inDialout bool, tools ...string) (Env, *porttest.Sys, *porttest.Discoverer) {
	sys := &porttest.Sys{Tools: map[string]bool{}, Name: "ben", Groups: map[string]bool{"dialout": inDialout}}
	for _, t := range tools {
		sys.Tools[t] = true
	}
	disc := &porttest.Discoverer{Hosts: []string{"192.168.0.103"}}
	opener := porttest.Opener{
		"192.168.0.103": clock("192.168.0.103", port.KindAwtrix, "0.98"),
		"192.168.0.120": porttest.StockClock{C: clock("192.168.0.120", port.KindStock, "1.7.6")},
	}
	return Env{
		Sys:     sys,
		Flasher: &porttest.Flasher{USB: []string{"/dev/ttyUSB0"}},
		Clocks:  clocks.Resolver{Opener: opener, Disc: disc},
	}, sys, disc
}

func report(results []health.Result) (string, error) {
	var b strings.Builder
	err := Report(func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }, results)
	return b.String(), err
}

func TestAllChecksPass(t *testing.T) {
	env, sys, _ := testEnv(true, "esptool")
	out, err := report(Run(context.Background(), env, false))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(sys.Runs) != 0 {
		t.Errorf("ran %v without --fix", sys.Runs)
	}
	if !strings.Contains(out, "awtrix3 firmware 0.98 at 192.168.0.103") {
		t.Errorf("output:\n%s", out)
	}
}

func TestMissingEsptoolFailsWithoutFix(t *testing.T) {
	env, sys, _ := testEnv(true, "uv")
	res := checkEsptool(context.Background(), env.Sys, false)
	if res.Rating != health.Fail || len(sys.Runs) != 0 || !strings.Contains(res.Detail, "--fix") {
		t.Errorf("result = %+v runs = %v", res, sys.Runs)
	}
}

func TestFixInstallsEsptoolWithUVThenPipx(t *testing.T) {
	env, sys, _ := testEnv(true, "uv", "pipx")
	sys.OnRun = func(string, []string) error { sys.Tools["esptool"] = true; return nil }
	res := checkEsptool(context.Background(), env.Sys, true)
	if res.Rating != health.OK || !res.Fixed || sys.Runs[0] != "uv tool install esptool" {
		t.Errorf("result = %+v runs = %v", res, sys.Runs)
	}
	env, sys, _ = testEnv(true, "pipx")
	sys.OnRun = func(string, []string) error { sys.Tools["esptool"] = true; return nil }
	checkEsptool(context.Background(), env.Sys, true)
	if sys.Runs[0] != "pipx install esptool" {
		t.Errorf("runs = %v", sys.Runs)
	}
}

func TestFixWithoutInstallerFails(t *testing.T) {
	env, _, _ := testEnv(true)
	if res := checkEsptool(context.Background(), env.Sys, true); res.Rating != health.Fail || !strings.Contains(res.Detail, "uv") {
		t.Errorf("result = %+v", res)
	}
}

func TestDialoutMissingAndFix(t *testing.T) {
	env, sys, _ := testEnv(false, "esptool")
	ports := []string{"/dev/ttyUSB0"}
	if res := checkDialout(context.Background(), env.Sys, ports, false); res.Rating != health.Fail {
		t.Errorf("result = %+v", res)
	}
	sys.OnRun = func(string, []string) error { sys.Groups["dialout"] = true; return nil }
	res := checkDialout(context.Background(), env.Sys, ports, true)
	if sys.Runs[0] != "sudo usermod -aG dialout ben" || !res.Fixed || res.Rating != health.OK {
		t.Errorf("result = %+v runs = %v", res, sys.Runs)
	}
}

func TestDialoutWarnsWhenSessionLacksGroup(t *testing.T) {
	env, sys, _ := testEnv(true, "esptool")
	sys.Closed = map[string]bool{"/dev/ttyUSB0": true}
	res := checkDialout(context.Background(), env.Sys, []string{"/dev/ttyUSB0"}, false)
	if res.Rating != health.Warn || !strings.Contains(res.Detail, "log out") {
		t.Errorf("result = %+v", res)
	}
}

func TestUSBAndNetworkWarnings(t *testing.T) {
	if res := checkUSB(nil); res.Rating != health.Warn || !strings.Contains(res.Detail, "data cable") {
		t.Errorf("usb = %+v", res)
	}
	if res := checkUSB([]string{"/dev/ttyUSB0", "/dev/ttyUSB1"}); res.Rating != health.Warn || !strings.Contains(res.Detail, "--port") {
		t.Errorf("usb = %+v", res)
	}
	env, _, disc := testEnv(true)
	disc.Hosts = nil
	if res := checkNetwork(context.Background(), env); res.Rating != health.Warn || !strings.Contains(res.Detail, "pixie setup") {
		t.Errorf("network = %+v", res)
	}
	env.Host = "10.0.0.5"
	if res := checkNetwork(context.Background(), env); res.Rating != health.Warn || !strings.Contains(res.Detail, "10.0.0.5") {
		t.Errorf("network = %+v", res)
	}
}

func TestNetworkListsEveryClock(t *testing.T) {
	env, _, disc := testEnv(true)
	disc.Hosts = []string{"192.168.0.120", "192.168.0.103"}
	res := checkNetwork(context.Background(), env)
	if res.Rating != health.OK || !strings.Contains(res.Detail, "awtrix3 firmware 0.98 at 192.168.0.103; stock firmware 1.7.6 at 192.168.0.120") {
		t.Errorf("network = %+v", res)
	}
}

func TestReportReturnsErrorOnFailure(t *testing.T) {
	out, err := report([]health.Result{{Name: "a"}, {Name: "b", Rating: health.Fail, Detail: "broken"}})
	if err == nil || !strings.Contains(out, "[FAIL] b") {
		t.Errorf("err=%v out=%s", err, out)
	}
}
