package project

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"flock/internal/config"
)

// EnvFor is a site's environment variables: the top-level `env:` section of its flock.yml and
// flock.local.yml files (see SettingsFiles; later files win, key by key). A worktree reads its
// own flock.yml, its site's flock.local.yml, then its own, like the other project settings.
//
// The values go to the processes Flock runs for the site (its dev server, FrankenPHP and Reverb
// processes) and, for a site served through FastCGI, to PHP as FastCGI variables, where they win
// over the project's .env like the variables of a share do. Values are taken as written:
// `DEBUG: true` and `PORT: 8080` are the text "true" and "8080".
//
// flock.yml is committed, so it is the wrong place for a secret: a value that must stay on this
// machine belongs in flock.local.yml, which stays out of git.
func EnvFor(find func(name string) (config.Site, bool), site config.Site) (map[string]string, error) {
	env := map[string]string{}
	for _, path := range SettingsFiles(find, site) {
		if err := applyEnv(path, env); err != nil {
			return nil, err
		}
	}
	if len(env) == 0 {
		return nil, nil
	}
	return env, nil
}

func applyEnv(path string, env map[string]string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var f struct {
		Env yaml.Node `yaml:"env"`
	}
	if err := yaml.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if f.Env.Kind == 0 {
		return nil
	}
	if f.Env.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: env must map names to values", path)
	}
	for i := 0; i+1 < len(f.Env.Content); i += 2 {
		key, value := f.Env.Content[i].Value, f.Env.Content[i+1]
		if value.Kind != yaml.ScalarNode {
			return fmt.Errorf("%s: env.%s must be a single value", path, key)
		}
		if !validEnvName(key) {
			return fmt.Errorf("%s: env.%s is not a name an environment variable can have", path, key)
		}
		if strings.ContainsAny(value.Value, "\r\n") {
			return fmt.Errorf("%s: env.%s can't hold a line break", path, key)
		}
		env[key] = value.Value
	}
	return nil
}

// validEnvName reports whether key can name an environment variable (the rule worktrees.env is
// held to as well).
func validEnvName(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		if r != '_' && !(r >= 'A' && r <= 'Z') && !(r >= 'a' && r <= 'z') && !(i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// EnvList is env as "NAME=value" strings, in name order, for a process's environment.
func EnvList(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(env))
	for _, k := range keys {
		out = append(out, k+"="+env[k])
	}
	return out
}
