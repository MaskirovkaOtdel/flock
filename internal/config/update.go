package config

import (
	"fmt"
	"os"
)

// Update edits config.json as one locked step: it takes the lock next to the file, reads the
// config as it stands then (not as the caller last saw it), applies change and saves. Two Flock
// commands running at the same time therefore cannot overwrite each other's edits: the second
// waits for the first to finish and starts from what the first one saved.
//
// The lock lives in its own file (config.json.lock): Save replaces config.json by rename, so a
// lock on the file itself would follow the old copy and let the next writer in too early. The
// lock file is never deleted; deleting it would hand two writers two different locks.
//
// Update returns the config as saved, so a caller can refresh what it loaded earlier.
func Update(root string, change func(*Config) error) (*Config, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}

	lock, err := os.OpenFile(file(root)+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()

	unlock, err := lockFile(lock)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", file(root), err)
	}
	defer unlock()

	cfg, err := Load(root)
	if err != nil {
		return nil, err
	}
	if err := change(cfg); err != nil {
		return nil, err
	}
	if err := cfg.Save(root); err != nil {
		return nil, err
	}
	return cfg, nil
}
