package supervisor

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Flock checks logs against the rotation threshold at startup, shutdown, and each interval.
// A log can exceed the threshold between checks or if rotation fails. Rotated files are
// deleted after logRetention while the watcher runs. Tests can shrink these values.
var (
	maxLogSize = int64(100 << 20) // 100 MB
	// logRetention is how long rotated log files are kept.
	logRetention = 30 * 24 * time.Hour
	// logCheckInterval is how often a running process's log is checked against maxLogSize.
	logCheckInterval = time.Minute
)

const rotatedLogTimeFormat = "20060102-150405.000000000"

var logRotationMu sync.Mutex

func openLog(path string) (io.WriteCloser, error) {
	if path == "" {
		return nopCloser{io.Discard}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// watchLog checks the log at path while a process writes to it: every
// logCheckInterval the file is rotated (copied aside and truncated in place, the logrotate
// copytruncate the process writing through an append-mode handle tolerates) once it reaches
// maxLogSize, and rotated files older than logRetention are deleted. A process that manages
// its own logs (managed, the catalog's managed_logs) is left alone. The returned function
// stops the watcher; call it when the process exits.
//
// The writer itself stays a plain *os.File on purpose: exec.Cmd treats any other writer as a
// pipe, and Wait then hangs on grandchildren that inherited the pipe.
func watchLog(path string, managed bool) (stop func()) {
	if path == "" || managed {
		return func() {}
	}
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		deleteOutdatedLogs(path)
		checkLog(path)
		tick := time.NewTicker(logCheckInterval)
		defer tick.Stop()
		for {
			select {
			case <-done:
				checkLog(path)
				return
			case <-tick.C:
				checkLog(path)
				deleteOutdatedLogs(path)
			}
		}
	}()
	return func() {
		close(done)
		<-stopped
	}
}

func checkLog(path string) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return
	}
	if err == nil && info.Size() >= maxLogSize {
		err = rotateLogFile(path)
	}
	if err != nil {
		log.Printf("supervisor: check log %q: %v", path, err)
	}
}

// rotateLogFile copies the log at path to a timestamped rotated file and truncates the log in
// place, so the process holding it open in append mode keeps writing to the same file, now
// empty. A few bytes written between the copy and the truncate can be lost; that is the usual
// copytruncate trade-off, and the alternative (renaming) would leave the process writing to
// the renamed file forever.
func rotateLogFile(path string) error {
	logRotationMu.Lock()
	defer logRotationMu.Unlock()
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	rotated := path + "." + time.Now().Format(rotatedLogTimeFormat)
	out, err := os.OpenFile(rotated, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(rotated)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(rotated)
		return closeErr
	}
	if err := os.Truncate(path, 0); err != nil {
		return err
	}
	return nil
}

func isRotatedLog(name, prefix string) bool {
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	suffix := strings.TrimPrefix(name, prefix)
	stamp, err := time.Parse(rotatedLogTimeFormat, suffix)
	return err == nil && stamp.Format(rotatedLogTimeFormat) == suffix
}

// ClearLog empties the active log and removes its rotated copies.
func ClearLog(path string) error {
	logRotationMu.Lock()
	defer logRotationMu.Unlock()

	if err := os.Truncate(path, 0); err != nil && !os.IsNotExist(err) {
		return err
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	prefix := filepath.Base(path) + "."
	for _, entry := range entries {
		if !entry.IsDir() && isRotatedLog(entry.Name(), prefix) {
			if err := os.Remove(filepath.Join(filepath.Dir(path), entry.Name())); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// deleteOutdatedLogs removes the rotated copies of the log at path (path.<timestamp>) whose
// modification time is older than logRetention. The log file itself is never removed.
func deleteOutdatedLogs(path string) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		log.Printf("supervisor: read rotated logs for %q: %v", path, err)
		return
	}
	prefix := filepath.Base(path) + "."
	cutoff := time.Now().Add(-logRetention)
	for _, e := range entries {
		if e.IsDir() || !isRotatedLog(e.Name(), prefix) {
			continue
		}
		info, err := e.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			err = os.Remove(filepath.Join(filepath.Dir(path), e.Name()))
		}
		if err != nil && !os.IsNotExist(err) {
			log.Printf("supervisor: clean rotated log %q: %v", filepath.Join(filepath.Dir(path), e.Name()), err)
		}
	}
}
