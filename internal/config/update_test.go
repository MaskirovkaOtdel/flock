package config

import (
	"fmt"
	"sync"
	"testing"
)

// Update starts from the config as it stands on disk, not from a copy the caller loaded
// earlier: an edit another writer saved in between survives.
func TestUpdateStartsFromTheSavedConfig(t *testing.T) {
	root := t.TempDir()

	stale, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}

	other := Default()
	other.DefaultPHP = "8.4"
	if err := other.Save(root); err != nil {
		t.Fatal(err)
	}

	saved, err := Update(root, func(cfg *Config) error {
		if cfg.DefaultPHP != "8.4" {
			t.Errorf("change saw DefaultPHP %q, want the saved %q", cfg.DefaultPHP, "8.4")
		}
		cfg.DefaultNode = "22"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.DefaultPHP != "8.4" || saved.DefaultNode != "22" {
		t.Errorf("saved %+v, want DefaultPHP 8.4 kept and DefaultNode 22 set", saved)
	}
	_ = stale // the copy a caller loaded before the other writer saved
}

// Two writers editing different parts of the config at the same time keep both edits: each
// Update waits for the other's lock and starts from what it saved.
func TestConcurrentUpdatesKeepEveryEdit(t *testing.T) {
	root := t.TempDir()
	if err := Default().Save(root); err != nil {
		t.Fatal(err)
	}

	const writers = 16
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			dir := fmt.Sprintf("/parked/%d", i)
			if _, err := Update(root, func(cfg *Config) error {
				cfg.Parked = append(cfg.Parked, dir)
				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Parked) != writers {
		t.Errorf("%d of %d parked directories survived: %v", len(cfg.Parked), writers, cfg.Parked)
	}
}

// A change that fails saves nothing.
func TestUpdateSavesNothingWhenTheChangeFails(t *testing.T) {
	root := t.TempDir()
	cfg := Default()
	cfg.DefaultPHP = "8.3"
	if err := cfg.Save(root); err != nil {
		t.Fatal(err)
	}

	if _, err := Update(root, func(cfg *Config) error {
		cfg.DefaultPHP = "9.9"
		return fmt.Errorf("no")
	}); err == nil {
		t.Fatal("Update returned no error for a failed change")
	}

	after, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if after.DefaultPHP != "8.3" {
		t.Errorf("DefaultPHP is %q after a failed change, want 8.3", after.DefaultPHP)
	}
}
