package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connorcarpenter/pixie"
	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp/awtrixtest"
	"github.com/connorcarpenter/pixie/internal/core/scene"
)

func buildPixie(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pixie")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func TestBinaryListsCommands(t *testing.T) {
	out, err := exec.Command(buildPixie(t), "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, c := range []string{"flash", "setup", "demo", "doctor", "device"} {
		if !strings.Contains(string(out), c) {
			t.Errorf("help has no %s command:\n%s", c, out)
		}
	}
}

func TestBinaryDemoShowsNamedSceneOnClock(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the clock reboot delay")
	}
	bin := buildPixie(t)
	f := awtrixtest.NewAwtrix()
	defer f.Close()
	gif := filepath.Join(t.TempDir(), "robot.gif")
	data, err := scene.RobotCoke().Encode(mustArt(t))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(gif, data, 0o644)
	out, err := exec.Command(bin, "demo", gif, "--name", "Katie", "--ip", f.Host()).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var shown []byte
	f.Lock()
	for name, data := range f.Files {
		if strings.HasPrefix(name, "/ICONS/pixie-") {
			shown = data
		}
	}
	f.Unlock()
	s, ok, _ := scene.Saved(shown)
	if !ok || s.Name != "Katie" || f.App != "pixie" {
		t.Errorf("scene=%+v app=%s\n%s", s, f.App, out)
	}
}

func mustArt(t *testing.T) scene.Art {
	t.Helper()
	art, err := pixie.SceneArt()
	if err != nil {
		t.Fatal(err)
	}
	return art
}
