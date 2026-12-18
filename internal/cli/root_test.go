package cli

import (
	"bytes"
	"strings"
	"testing"
)

// The conventional version flags print Flock's own version, in the same shape as the
// `flock version` subcommand, instead of erroring or (on Linux) reaching util-linux flock.
func TestVersionFlags(t *testing.T) {
	for _, arg := range []string{"--version", "-v"} {
		root := NewRootCommand()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{arg})
		if err := root.Execute(); err != nil {
			t.Fatalf("%s: %v", arg, err)
		}
		if got, want := strings.TrimSpace(out.String()), "flock "+Version; got != want {
			t.Errorf("%s: got %q, want %q", arg, got, want)
		}
	}
}
