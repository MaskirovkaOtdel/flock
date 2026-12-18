package daemon

import (
	"context"
	"sync"
	"testing"

	"flock/internal/config"
	"flock/internal/supervisor"
)

// The daemon's service fields (mail, collector, webUp) are reconciled by reloads while the
// API answers Status and Services requests concurrently. These tests drive that interleaving
// so `go test -race` can see any access that skips the daemon's mutex.

// TestEnsureWritersRaceReaders hammers ensureMail and ensureCollector (the reload-side
// writers) while Status and Services read the fields they publish.
func TestEnsureWritersRaceReaders(t *testing.T) {
	root := shortTempDir(t)
	d := &daemon{root: root, procs: supervisor.New()}

	cfg := config.Default()
	cfg.DefaultPHP, cfg.DefaultNode = "8.5", "22" // as after the first run
	cfg.Dumps = true

	d.mu.Lock()
	d.cfg = cfg
	d.mu.Unlock()

	done := make(chan struct{})
	var readers sync.WaitGroup
	for range 2 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				_ = d.Status()
				_ = d.Services()
			}
		}()
	}

	// A fresh port on every call makes every ensure stop the running server and start a
	// new one, which is when the fields are rewritten. Each call gets its own copy of the
	// config, as reload gets a fresh one from disk: the published d.cfg is never mutated.
	for range 60 {
		c := *cfg
		c.Ports.SMTP = freePort(t)
		c.Ports.Agent = freePort(t)
		if err := d.ensureMail(&c); err != nil {
			t.Fatal(err)
		}
		if err := d.ensureCollector(&c); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	readers.Wait()

	mailSrv, collector := d.mailServer(), d.captureCollector()
	if mailSrv != nil {
		_ = mailSrv.Shutdown()
	}
	if collector != nil {
		_ = collector.Close()
	}
}

// TestReloadRacesStatusAndServices drives the web-up writer through real reloads: every
// successful applyWeb rewrites webUp, while the API serves Status and Services.
func TestReloadRacesStatusAndServices(t *testing.T) {
	root, cfg := testRoot(t, func(c *config.Config) {
		c.Dumps = true
		c.Ports.Agent = freePort(t)
	})
	client := startDaemon(t, root)
	ctx := context.Background()

	done := make(chan struct{})
	var readers sync.WaitGroup
	for range 2 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				_, _ = client.Status(ctx)
				_, _ = client.Services(ctx)
			}
		}()
	}

	for range 10 {
		cfg.Ports.SMTP = freePort(t)
		cfg.Ports.Agent = freePort(t)
		if err := cfg.Save(root); err != nil {
			t.Fatal(err)
		}
		if _, err := client.Reload(ctx); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	readers.Wait()
}
