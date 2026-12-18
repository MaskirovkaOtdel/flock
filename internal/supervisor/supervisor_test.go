//go:build !windows

package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func countLines(path, needle string) int {
	data, _ := os.ReadFile(path)
	return strings.Count(string(data), needle)
}

func TestRestartsCrashedProcessAndStopsIt(t *testing.T) {
	log := filepath.Join(t.TempDir(), "p.log")
	s := New()
	s.Ensure(Spec{Name: "crashy", Path: "/bin/sh", Args: []string{"-c", "echo hello; exit 1"}, LogFile: log})

	waitFor(t, func() bool { return countLines(log, "hello") >= 2 })

	st := s.Status()
	if len(st) != 1 || st[0].Restarts < 1 || !strings.Contains(st[0].LastErr, "exit status 1: hello") {
		t.Fatalf("crash not reported: %+v", st)
	}
	s.StopAll()

	if len(s.Running()) != 0 {
		t.Fatal("expected nothing running")
	}
}

func TestEnsureIsIdempotentAndRestartsOnSpecChange(t *testing.T) {
	log := filepath.Join(t.TempDir(), "p.log")
	s := New()
	defer s.StopAll()

	spec := Spec{Name: "sleeper", Path: "/bin/sh", Args: []string{"-c", "echo up; sleep 60"}, LogFile: log}
	s.Ensure(spec)
	s.Ensure(spec)
	waitFor(t, func() bool { return countLines(log, "up") == 1 })

	spec.Env = []string{"X=1"}
	s.Ensure(spec)
	waitFor(t, func() bool { return countLines(log, "up") == 2 && countLines(log, "stopped") == 1 })
}

func TestRetainStopsUnlistedProcesses(t *testing.T) {
	s := New()
	defer s.StopAll()

	s.Ensure(Spec{Name: "a", Path: "/bin/sleep", Args: []string{"60"}})
	s.Ensure(Spec{Name: "b", Path: "/bin/sleep", Args: []string{"60"}})
	s.Retain(map[string]bool{"a": true})

	if got := s.Running(); len(got) != 1 || got[0] != "a" {
		t.Fatalf("want [a], got %v", got)
	}
}

func TestStopFuncReplacesTheSignalAndDoesNotCauseRestarts(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "p.log")
	flag := filepath.Join(dir, "stop")
	// The process ignores SIGTERM and only exits when the flag file appears.
	script := "trap '' TERM; echo up; while [ ! -e " + flag + " ]; do sleep 0.05; done; echo graceful"
	stops := 0
	spec := Spec{Name: "svc", Path: "/bin/sh", Args: []string{"-c", script}, LogFile: log,
		Stop: func() error { stops++; return os.WriteFile(flag, nil, 0o600) }}

	s := New()
	s.Ensure(spec)
	waitFor(t, func() bool { return countLines(log, "up") == 1 })

	// A new closure for the same command is the same process.
	spec.Stop = func() error { stops++; return os.WriteFile(flag, nil, 0o600) }
	if s.Ensure(spec) {
		t.Fatal("Ensure restarted a process whose spec only differs in Stop")
	}

	start := time.Now()
	s.StopAll()
	if stops != 1 || countLines(log, "graceful") != 1 || time.Since(start) > 5*time.Second {
		t.Fatalf("Stop not used: %d calls, log:\n%s", stops, readFile(log))
	}
}

func TestFailingStopFuncFallsBackToTheSignal(t *testing.T) {
	log := filepath.Join(t.TempDir(), "p.log")
	s := New()
	s.Ensure(Spec{Name: "svc", Path: "/bin/sh", Args: []string{"-c", "echo up; sleep 60"}, LogFile: log,
		Stop: func() error { return errors.New("no pipe") }})
	waitFor(t, func() bool { return countLines(log, "up") == 1 })

	start := time.Now()
	s.StopAll()
	if time.Since(start) > 5*time.Second || countLines(log, "graceful stop of svc failed: no pipe") != 1 {
		t.Fatalf("no fallback to SIGTERM, log:\n%s", readFile(log))
	}
}

// stubborn returns a spec for a process that ignores SIGTERM and only exits
// once its Stop func has run; the func announces the halt on halting, then
// stays blocked until release is closed, so a test can hold a halt in flight
// for exactly as long as it wants without sleeping.
func stubborn(dir, name string, halting chan<- struct{}, release <-chan struct{}) Spec {
	flag := filepath.Join(dir, "stop-"+name)
	script := "trap '' TERM; echo up; while [ ! -e " + flag + " ]; do sleep 0.05; done"
	var once sync.Once
	return Spec{Name: name, Path: "/bin/sh", Args: []string{"-c", script}, LogFile: filepath.Join(dir, name+".log"),
		Stop: func() error {
			once.Do(func() { close(halting) })
			<-release
			return os.WriteFile(flag, nil, 0o600)
		}}
}

func TestEnsureHaltDoesNotBlockOtherOperations(t *testing.T) {
	dir := t.TempDir()
	halting := make(chan struct{})
	release := make(chan struct{})
	spec := stubborn(dir, "svc", halting, release)

	s := New()
	s.Ensure(spec)
	waitFor(t, func() bool { return countLines(spec.LogFile, "up") == 1 })

	changed := spec
	changed.Env = []string{"X=1"}
	ensured := make(chan bool, 1)
	go func() { ensured <- s.Ensure(changed) }()

	<-halting // the restart is now stuck inside the old process's halt

	// Status, Running and Paths take the supervisor mutex; while a halt held
	// it, they waited for the whole halt (up to ~15s for a stubborn process).
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		s.Status()
		s.Running()
		s.Paths()
	}()
	select {
	case <-answered:
	case <-time.After(10 * time.Second):
		t.Fatal("supervisor operations blocked behind a halt")
	}

	close(release)
	if !<-ensured {
		t.Fatal("Ensure did not report the restart")
	}
	waitFor(t, func() bool { return countLines(spec.LogFile, "up") >= 2 })
	s.StopAll()
}

func TestRetainHaltsConcurrentlyAndOffTheLock(t *testing.T) {
	dir := t.TempDir()
	release := make(chan struct{})
	entered := make(chan string, 2)
	stop := func(name string) func() error {
		return func() error {
			entered <- name
			<-release
			return os.WriteFile(filepath.Join(dir, "stop-"+name), nil, 0o600)
		}
	}
	spec := func(name string) Spec {
		spec := stubborn(dir, name, make(chan struct{}), release)
		spec.Stop = stop(name)
		return spec
	}

	s := New()
	s.Ensure(spec("a"))
	s.Ensure(spec("b"))
	waitFor(t, func() bool {
		return countLines(filepath.Join(dir, "a.log"), "up") == 1 && countLines(filepath.Join(dir, "b.log"), "up") == 1
	})

	done := make(chan struct{})
	go func() { defer close(done); s.Retain(map[string]bool{}) }()

	// Both halts must be in flight at once: halting one at a time would leave
	// the first Stop waiting on release forever. And the map is already
	// empty, so the lock cannot be what the halts are holding.
	got := map[string]bool{}
	for len(got) < 2 {
		select {
		case name := <-entered:
			got[name] = true
		case <-time.After(10 * time.Second):
			t.Fatal("Retain halted the processes one at a time")
		}
	}
	if names := s.Running(); len(names) != 0 {
		t.Fatalf("processes still listed while their halts are in flight: %v", names)
	}

	close(release)
	<-done
}

func readFile(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}
