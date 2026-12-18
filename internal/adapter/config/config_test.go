package config

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/connorcarpenter/pixie/internal/port"
)

func TestLoadAbsentIsEmpty(t *testing.T) {
	c, err := Store{Dir: t.TempDir()}.Load()
	if err != nil || len(c.Clocks) != 0 || c.Default != "" {
		t.Fatalf("%+v, %v", c, err)
	}
}

func TestUpdateSavesAndFailureSavesNothing(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "pixie")}
	err := s.Update(func(c *port.Config) error {
		c.Clocks = append(c.Clocks, port.RememberedClock{ID: "awtrix_1", Name: "kitchen", Host: "10.0.0.5", Kind: port.KindAwtrix})
		c.Default = "kitchen"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := s.Update(func(c *port.Config) error { c.Default = "x"; return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	c, err := s.Load()
	if err != nil || c.Default != "kitchen" || c.Clock("kitchen").Host != "10.0.0.5" {
		t.Fatalf("%+v, %v", c, err)
	}
	if st, _ := os.Stat(s.Dir); st.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", st.Mode())
	}
	left, _ := filepath.Glob(filepath.Join(s.Dir, ".config-*"))
	if len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestConcurrentUpdatesLoseNothing(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Separate Store values, like separate pixie processes.
			err := Store{Dir: s.Dir}.Update(func(c *port.Config) error {
				if c.Data == nil {
					c.Data = map[string]string{}
				}
				c.Data["k"+strconv.Itoa(i)] = "v"
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	c, err := s.Load()
	if err != nil || len(c.Data) != 20 {
		t.Fatalf("%d keys, %v", len(c.Data), err)
	}
}

func TestBadConfigIsAnError(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "config.json"), []byte("{"), 0o600)
	if _, err := (Store{Dir: d}).Load(); err == nil {
		t.Fatal("bad JSON accepted")
	}
}

func TestIcons(t *testing.T) {
	d := t.TempDir()
	f := Files{Dir: d}
	if m, err := f.Icons(); err != nil || len(m) != 0 {
		t.Fatalf("absent dir: %v %v", m, err)
	}
	os.MkdirAll(f.IconDir(), 0o700)
	os.WriteFile(filepath.Join(f.IconDir(), "star.pix"), []byte("p"), 0o600)
	os.WriteFile(filepath.Join(f.IconDir(), "cat.gif"), []byte("g"), 0o600)
	os.WriteFile(filepath.Join(f.IconDir(), "notes.txt"), []byte("x"), 0o600)
	m, err := f.Icons()
	if err != nil || len(m) != 2 || string(m["star.pix"]) != "p" || string(m["cat.gif"]) != "g" {
		t.Fatalf("%v %v", m, err)
	}
}
