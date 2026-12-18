package awtrixhttp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp"
	"github.com/connorcarpenter/pixie/internal/adapter/awtrixhttp/awtrixtest"
	"github.com/connorcarpenter/pixie/internal/port"
)

func TestRunFileRoundTrip(t *testing.T) {
	f := awtrixtest.NewAwtrix()
	defer f.Close()
	c := awtrixhttp.New(f.Host())
	ctx := context.Background()
	if _, found, err := c.ReadRunFile(ctx); found || err != nil {
		t.Fatalf("found=%v err=%v", found, err)
	}
	off, cb := false, ""
	want := port.RunState{RunID: "ab", Owner: "laptop:1", Alive: "http://h/b/t/alive", Phase: port.PhaseStarting, BlocknBefore: &off, CallbackBefore: &cb}
	if err := c.WriteRunFile(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, found, err := c.ReadRunFile(ctx)
	if !found || err != nil || got.RunID != "ab" || got.Owner != "laptop:1" || *got.BlocknBefore || *got.CallbackBefore != "" {
		t.Fatalf("got %+v found=%v err=%v", got, found, err)
	}
	if err := c.DeleteRunFile(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteRunFile(ctx); err != nil {
		t.Errorf("second delete: %v", err)
	}
}

func TestCallbackKeepsOtherKeysAndBackupIsTakenOnce(t *testing.T) {
	f := awtrixtest.NewAwtrix()
	defer f.Close()
	f.Files["/dev.json"] = []byte(`{"bri":5,"button_callback":"http://ha/x"}`)
	c := awtrixhttp.New(f.Host())
	ctx := context.Background()
	if err := c.BackupDevConfig(ctx); err != nil {
		t.Fatal(err)
	}
	ours := "http://10.0.0.2:7311/b/tok"
	if err := c.SetCallback(ctx, &ours); err != nil {
		t.Fatal(err)
	}
	var dev map[string]any
	json.Unmarshal(f.Files["/dev.json"], &dev)
	if dev["bri"] != 5.0 || dev["button_callback"] != ours {
		t.Errorf("dev.json = %s", f.Files["/dev.json"])
	}
	if err := c.BackupDevConfig(ctx); err != nil {
		t.Fatal(err)
	}
	cb, hasKey, found, err := c.BackupCallback(ctx)
	if cb != "http://ha/x" || !hasKey || !found || err != nil {
		t.Errorf("backup = %q %v %v %v", cb, hasKey, found, err)
	}
	if err := c.SetCallback(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := c.Callback(ctx); ok || got != "" {
		t.Errorf("callback after removal = %q", got)
	}
	if err := c.DeleteDevBackup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, found, _ := c.BackupCallback(ctx); found {
		t.Error("backup still there")
	}
}

func TestBackupOfMissingDevJSONIsEmpty(t *testing.T) {
	f := awtrixtest.NewAwtrix()
	defer f.Close()
	c := awtrixhttp.New(f.Host())
	ctx := context.Background()
	if err := c.BackupDevConfig(ctx); err != nil {
		t.Fatal(err)
	}
	if _, hasKey, found, err := c.BackupCallback(ctx); hasKey || !found || err != nil {
		t.Errorf("hasKey=%v found=%v err=%v", hasKey, found, err)
	}
}

func TestBadDevJSONIsAnError(t *testing.T) {
	f := awtrixtest.NewAwtrix()
	defer f.Close()
	f.Files["/dev.json"] = []byte(`{nope`)
	if _, _, err := awtrixhttp.New(f.Host()).Callback(context.Background()); err == nil {
		t.Error("bad /dev.json accepted")
	}
}

func TestBlockNav(t *testing.T) {
	f := awtrixtest.NewAwtrix()
	defer f.Close()
	c := awtrixhttp.New(f.Host())
	ctx := context.Background()
	if err := c.SetBlockNav(ctx, true); err != nil {
		t.Fatal(err)
	}
	if on, err := c.BlockNav(ctx); !on || err != nil {
		t.Errorf("on=%v err=%v", on, err)
	}
}
