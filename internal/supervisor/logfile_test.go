package supervisor

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// shrinkLogs points the rotation bounds at test sizes for the duration of a test.
func shrinkLogs(t *testing.T, size int64, retention, interval time.Duration) {
	t.Helper()
	oldSize, oldRetention, oldInterval := maxLogSize, logRetention, logCheckInterval
	maxLogSize, logRetention, logCheckInterval = size, retention, interval
	t.Cleanup(func() { maxLogSize, logRetention, logCheckInterval = oldSize, oldRetention, oldInterval })
}

func rotatedFiles(t *testing.T, path string) []string {
	t.Helper()
	matches, err := filepath.Glob(path + ".*")
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func appendTo(t *testing.T, path, data string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(data); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func waitForLog(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWatchLogRotatesAtTheCap(t *testing.T) {
	shrinkLogs(t, 100, 30*24*time.Hour, 10*time.Millisecond)
	path := filepath.Join(t.TempDir(), "svc.log")

	stop := watchLog(path, false)
	defer stop()
	appendTo(t, path, strings.Repeat("x", 300))

	waitForLog(t, func() bool {
		if len(rotatedFiles(t, path)) == 0 {
			return false
		}
		info, err := os.Stat(path)
		return err == nil && info.Size() == 0
	})

	rotated, err := os.ReadFile(rotatedFiles(t, path)[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(rotated) != 300 {
		t.Fatalf("rotated file holds %d bytes, want the 300 written", len(rotated))
	}

	// Writing after the rotation lands in the fresh log, not the rotated one.
	appendTo(t, path, "after")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "after" {
		t.Fatalf("log after rotation holds %q, want %q", data, "after")
	}
}

func TestWatchLogDeletesRotatedFilesPastRetention(t *testing.T) {
	shrinkLogs(t, 1<<20, 30*24*time.Hour, time.Hour)
	dir := t.TempDir()
	path := filepath.Join(dir, "svc.log")

	old := path + ".20000101-000000.000000000"
	fresh := path + ".29990101-000000.000000000"
	unrelated := path + ".backup"
	for _, f := range []string{old, fresh, unrelated} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-31 * 24 * time.Hour)
	for _, f := range []string{old, unrelated} {
		if err := os.Chtimes(f, past, past); err != nil {
			t.Fatal(err)
		}
	}

	stop := watchLog(path, false)
	defer stop()

	waitForLog(t, func() bool {
		_, err := os.Stat(old)
		return os.IsNotExist(err)
	})
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("rotated file inside the retention was deleted: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file was deleted: %v", err)
	}
}

func TestWatchLogLeavesManagedLogsAlone(t *testing.T) {
	shrinkLogs(t, 10, 30*24*time.Hour, 10*time.Millisecond)
	path := filepath.Join(t.TempDir(), "svc.log")

	stop := watchLog(path, true)
	defer stop()
	appendTo(t, path, strings.Repeat("x", 100))
	time.Sleep(100 * time.Millisecond)

	if rotated := rotatedFiles(t, path); len(rotated) != 0 {
		t.Fatalf("a self-managed log was rotated: %v", rotated)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 100 {
		t.Fatalf("managed log is %d bytes, want the 100 written", info.Size())
	}
}

func TestWatchLogStopWaitsForCleanup(t *testing.T) {
	shrinkLogs(t, 10, time.Hour, time.Hour)
	path := filepath.Join(t.TempDir(), "svc.log")
	old := path + ".20000101-000000.000000000"
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}

	stop := watchLog(path, false)
	stop()
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("cleanup did not finish before stop returned: %v", err)
	}
}

func TestWatchLogExpiresFilesWithoutRotation(t *testing.T) {
	shrinkLogs(t, 1<<20, time.Hour, 10*time.Millisecond)
	path := filepath.Join(t.TempDir(), "svc.log")
	old := path + ".20000101-000000.000000000"
	stop := watchLog(path, false)
	defer stop()

	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	waitForLog(t, func() bool {
		_, err := os.Stat(old)
		return os.IsNotExist(err)
	})
}

func TestWatchLogRotatesOnStopWithOpenWriter(t *testing.T) {
	shrinkLogs(t, 10, time.Hour, time.Hour)
	path := filepath.Join(t.TempDir(), "svc.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stop := watchLog(path, false)
	if _, err := f.WriteString("before rotation"); err != nil {
		t.Fatal(err)
	}
	stop()
	if _, err := f.WriteString("after"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "after" {
		t.Fatalf("active log after rotation = %q, %v", data, err)
	}
	rotated := rotatedFiles(t, path)
	if len(rotated) != 1 {
		t.Fatalf("got %d rotated files, want 1", len(rotated))
	}
	data, err = os.ReadFile(rotated[0])
	if err != nil || string(data) != "before rotation" {
		t.Fatalf("rotated log = %q, %v", data, err)
	}
}

func TestWatchLogRotatesOversizedLogOnStartup(t *testing.T) {
	shrinkLogs(t, 10, time.Hour, time.Hour)
	path := filepath.Join(t.TempDir(), "svc.log")
	appendTo(t, path, "oversized log")
	stop := watchLog(path, false)
	defer stop()
	waitForLog(t, func() bool {
		info, err := os.Stat(path)
		return err == nil && info.Size() == 0 && len(rotatedFiles(t, path)) == 1
	})
}

func TestCleanupReportsReadFailure(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	path := filepath.Join(t.TempDir(), "missing", `svc\log`)
	deleteOutdatedLogs(path)
	if !strings.Contains(output.String(), strconv.Quote(path)) || !strings.Contains(output.String(), "read rotated logs") {
		t.Fatalf("cleanup failure not reported: %q", output.String())
	}
}
