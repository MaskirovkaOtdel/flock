package config

import (
	"errors"
	"testing"
)

// A CLI command loads config.json at start and saves it at the end; a daemon edit saved in
// between used to be silently discarded by that save. Save now refuses a stale snapshot, and
// the second writer's edits stay on disk.
func TestSaveRefusesAStaleSnapshot(t *testing.T) {
	root := t.TempDir()
	if err := Default().Save(root); err != nil {
		t.Fatal(err)
	}

	stale, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}

	fresh.DefaultPHP = "8.4"
	if err := fresh.Save(root); err != nil {
		t.Fatal(err)
	}

	stale.DefaultNode = "22"
	if err := stale.Save(root); !errors.Is(err, ErrChanged) {
		t.Fatalf("stale save: got %v, want ErrChanged", err)
	}

	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultPHP != "8.4" || cfg.DefaultNode == "22" {
		t.Fatalf("the first writer's edit was not kept: %+v", cfg)
	}

	// A writer that loads again and re-applies its change saves fine.
	retry, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	retry.DefaultNode = "22"
	if err := retry.Save(root); err != nil {
		t.Fatalf("save after reloading: %v", err)
	}
}

// A config that did not come from Load has nothing to compare against and always saves:
// first-run creation and the daemon's own fixtures rely on it.
func TestSaveWithoutLoadAlwaysSaves(t *testing.T) {
	root := t.TempDir()
	if err := Default().Save(root); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	cfg.DefaultPHP = "8.3"
	if err := cfg.Save(root); err != nil {
		t.Fatalf("save over an existing file without a load: %v", err)
	}
}
