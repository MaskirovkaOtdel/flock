package config

import (
	"fmt"
	"sync"
	"testing"
)

// Overlapping flock commands share one config.json. Every writer used to write the same
// config.json.tmp, so one writer renamed the temp file out from under another and the save
// failed with "rename config.json.tmp config.json: no such file or directory" - 73 of 200
// saves in the run that found this. Each save now writes its own temp file.
func TestSaveConcurrentWriters(t *testing.T) {
	root := t.TempDir()

	const writers, saves = 8, 25
	errs := make(chan error, writers*saves)
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range saves {
				cfg := Default()
				cfg.DefaultPHP = fmt.Sprintf("8.%d", w)
				cfg.DefaultNode = fmt.Sprintf("%d.%d", w, i)
				if err := cfg.Save(root); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent save: %v", err)
	}

	// Whatever landed last is a whole config, not a torn mix of two writers.
	if _, err := Load(root); err != nil {
		t.Fatalf("final config does not parse: %v", err)
	}
}
