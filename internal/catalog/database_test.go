package catalog

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCheckDatabaseName(t *testing.T) {
	valid := []string{"acme", "acme_feature-x", "A1", strings.Repeat("a", 64)}
	for _, name := range valid {
		if err := CheckDatabaseName(name); err != nil {
			t.Errorf("CheckDatabaseName(%q): %v", name, err)
		}
	}
	invalid := []string{"", "acme`", "a`; DROP DATABASE mysql; --", "has space", "dot.name", "semi;colon", strings.Repeat("a", 65)}
	for _, name := range invalid {
		if err := CheckDatabaseName(name); !errors.Is(err, ErrInvalid) {
			t.Errorf("CheckDatabaseName(%q): %v, want ErrInvalid", name, err)
		}
	}
}

// TestCreateDatabaseRejectsInvalidNames proves the rejection happens before any
// client runs: the root holds no installed server, so a name that passed the
// check would fail with the tool lookup error instead.
func TestCreateDatabaseRejectsInvalidNames(t *testing.T) {
	err := CreateDatabase(context.Background(), t.TempDir(), "mysql", "9.0", 1, "a`; DROP DATABASE mysql; --")
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("CreateDatabase with an injecting name: %v, want ErrInvalid", err)
	}
}
