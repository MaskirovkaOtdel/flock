package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzSettingsApply fuzzes flock.yml worktrees settings parsing.
func FuzzSettingsApply(f *testing.F) {
	f.Add([]byte("worktrees:\n  database: copy\n  auto: true\n"))
	f.Add([]byte("worktrees:\n  env:\n    DEBUG: true\n    PORT: 8080\n"))
	f.Add([]byte("worktrees:\n  copy: [a, b]\n  hooks:\n    after_create: [echo hi]\n"))
	f.Add([]byte("worktrees:\n  env:\n    X:\n      nested: 1\n"))
	f.Add([]byte(":\n- [\n"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "flock.yml")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		s := Defaults()
		_ = s.apply(path)
	})
}
