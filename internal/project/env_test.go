package project

import (
	"path/filepath"
	"slices"
	"testing"

	"flock/internal/config"
)

func TestEnvForReadsTheTopLevelEnvSection(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{}
	site := config.Site{Name: "app", Path: dir}

	if env, err := EnvFor(cfg.FindSite, site); err != nil || env != nil {
		t.Fatalf("without files: got %v, %v", env, err)
	}

	// Values as written: numbers and booleans are text in an environment.
	writeSettings(t, filepath.Join(dir, ConfigFile), "env:\n  TYPO3_CONTEXT: Development/Local\n  PORT: 8080\n  DEBUG: true\nworktrees:\n  env:\n    NOT_THIS: section\n")
	env, err := EnvFor(cfg.FindSite, site)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"TYPO3_CONTEXT": "Development/Local", "PORT": "8080", "DEBUG": "true"}
	if len(env) != len(want) {
		t.Fatalf("got %v", env)
	}
	for k, v := range want {
		if env[k] != v {
			t.Errorf("%s: got %q, want %q", k, env[k], v)
		}
	}
	if got := EnvList(env); !slices.Equal(got, []string{"DEBUG=true", "PORT=8080", "TYPO3_CONTEXT=Development/Local"}) {
		t.Errorf("EnvList: got %v", got)
	}

	// flock.local.yml wins key by key; the committed values it doesn't name stay.
	writeSettings(t, filepath.Join(dir, LocalFile), "env:\n  DEBUG: false\n  LOCAL_ONLY: yes\n")
	env, err = EnvFor(cfg.FindSite, site)
	if err != nil {
		t.Fatal(err)
	}
	if env["DEBUG"] != "false" || env["LOCAL_ONLY"] != "yes" || env["PORT"] != "8080" {
		t.Errorf("after flock.local.yml: got %v", env)
	}
}

func TestEnvForRejectsWhatAnEnvironmentCannotHold(t *testing.T) {
	for name, content := range map[string]string{
		"a name with a dash":  "env:\n  NOT-A-NAME: x\n",
		"a nested value":      "env:\n  OUTER:\n    INNER: x\n",
		"a list as the value": "env:\n  THINGS: [a, b]\n",
		"a list as env":       "env: [A]\n",
	} {
		dir := t.TempDir()
		cfg := &config.Config{}
		writeSettings(t, filepath.Join(dir, ConfigFile), content)
		if _, err := EnvFor(cfg.FindSite, config.Site{Name: "app", Path: dir}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestEnvForAWorktreeFollowsItsSettingsFiles(t *testing.T) {
	parent, wt := t.TempDir(), t.TempDir()
	cfg := &config.Config{Sites: []config.Site{{Name: "shop", Path: parent}}}
	site := config.Site{Name: "feature.shop", Path: wt, Parent: "shop"}

	writeSettings(t, filepath.Join(parent, ConfigFile), "env:\n  FROM: site-yml\n")
	writeSettings(t, filepath.Join(wt, ConfigFile), "env:\n  FROM: worktree-yml\n  WT: 1\n")
	writeSettings(t, filepath.Join(parent, LocalFile), "env:\n  FROM: site-local\n")
	writeSettings(t, filepath.Join(wt, LocalFile), "env:\n  OWN: local\n")

	env, err := EnvFor(cfg.FindSite, site)
	if err != nil {
		t.Fatal(err)
	}
	// The worktree's flock.yml, then its site's flock.local.yml, then its own: FROM is the
	// site's local value, not the branch's.
	if env["FROM"] != "site-local" || env["WT"] != "1" || env["OWN"] != "local" || len(env) != 3 {
		t.Errorf("got %v", env)
	}
}
