package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"flock/internal/api"
	"flock/internal/golang"
	"flock/internal/node"
	"flock/internal/php"
)

// The shims only offer an install for these typed errors, so they must survive resolveTool.
func TestMissingVersionsAreTypedErrors(t *testing.T) {
	s := &state{root: t.TempDir(), cfg: withDefaults()}

	_, _, _, err := resolveTool(s, t.TempDir(), "composer", nil)
	var phpErr *phpMissingError
	if !errors.As(err, &phpErr) || phpErr.minor != s.cfg.DefaultPHP {
		t.Fatalf("missing PHP: got %v", err)
	}
	if !strings.Contains(err.Error(), "flock php install "+s.cfg.DefaultPHP) {
		t.Fatalf("the error must say how to install it: %v", err)
	}

	_, _, _, err = resolveTool(s, t.TempDir(), "npm", nil)
	var nodeErr *node.NotInstalledError
	if !errors.As(err, &nodeErr) || nodeErr.Spec != s.cfg.DefaultNode {
		t.Fatalf("missing Node: got %v", err)
	}
}

// A piped (non-interactive) shim call whose project pins a Node.js version that is not
// installed must install it instead of failing on every call (#14: MCP hooks run piped).
// Interactive callers keep the prompt-first offerInstall path, and other missing
// versions are not installed unattended.
func TestMissingNodeIsInstalledForNonInteractiveShimCalls(t *testing.T) {
	root := t.TempDir()
	cfg := withDefaults()
	cfg.DefaultNode = "24" // the first run's newest LTS; the project below pins 22
	s := &state{root: root, cfg: cfg}

	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".nvmrc"), []byte("22\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Fail-before: with nothing installed, resolving the pinned 22 fails typed.
	_, _, _, err := resolveTool(s, project, "node", nil)
	var nodeErr *node.NotInstalledError
	if !errors.As(err, &nodeErr) || nodeErr.Spec != "22" {
		t.Fatalf("missing pinned Node: got %v", err)
	}

	// Fake the install boundary: record the spec and lay down an installed 22.x,
	// the way installNode would, without downloading anything.
	var installedSpec string
	beforeInstall, beforeInteractive := installNodeVersion, shimInteractive
	t.Cleanup(func() { installNodeVersion, shimInteractive = beforeInstall, beforeInteractive })
	installNodeVersion = func(_ context.Context, s *state, spec string, _ io.Writer) error {
		installedSpec = spec
		bin := filepath.Join(node.VersionDir(s.root, "22.14.0"), "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(bin, "node"), nil, 0o755)
	}

	// Piped: installs the pinned version, and the shim resolves afterwards.
	shimInteractive = func() bool { return false }
	installed, installErr := installMissingNode(context.Background(), s, err)
	if installErr != nil || !installed || installedSpec != "22" {
		t.Fatalf("piped call: installed=%v spec=%q err=%v", installed, installedSpec, installErr)
	}
	wantBin, _ := node.BinDir(root, "22.14.0")
	wantPath := filepath.Join(wantBin, "node")
	if runtime.GOOS == "windows" {
		wantPath += ".exe"
	}
	if path, _, _, err := resolveTool(s, project, "node", nil); err != nil || path != wantPath {
		t.Fatalf("after install the shim must resolve: %q (want %q) %v", path, wantPath, err)
	}

	// Interactive: no unattended install; the prompt path decides instead.
	installedSpec = ""
	shimInteractive = func() bool { return true }
	if installed, installErr := installMissingNode(context.Background(), s, &node.NotInstalledError{Spec: "20"}); installed || installErr != nil || installedSpec != "" {
		t.Fatalf("interactive call must not install unattended: %v %q %v", installed, installedSpec, installErr)
	}

	// Node only: a missing PHP version is not installed unattended.
	shimInteractive = func() bool { return false }
	if installed, installErr := installMissingNode(context.Background(), s, &phpMissingError{minor: "8.5"}); installed || installErr != nil || installedSpec != "" {
		t.Fatalf("missing PHP must not install unattended: %v %q %v", installed, installedSpec, installErr)
	}
}

func TestPHPQuestionSaysWhatInstallingTakes(t *testing.T) {
	ask := func(v api.PHPRelease) string {
		t.Helper()
		v.Minor = "8.5"
		q, err := phpQuestion(v)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}

	available := api.PHPRelease{Release: php.Release{Latest: "8.5.11", Size: 64 << 20}}
	if q := ask(available); !strings.Contains(q, "Download PHP 8.5.11 (64 MB)") {
		t.Errorf("available: %q", q)
	}
	running := available
	running.Job = &php.Job{State: "running"}
	if q := ask(running); !strings.Contains(q, "already downloading") {
		t.Errorf("running install: %q", q)
	}

	if _, err := phpQuestion(api.PHPRelease{Release: php.Release{Minor: "9.0"}}); err == nil || !strings.Contains(err.Error(), "no build of it is published") {
		t.Errorf("a version without a build must not prompt but explain: %v", err)
	}
}

func TestWildcardNoteMentionsTheHostsFileOnlyOnWindows(t *testing.T) {
	var out strings.Builder
	wildcardNote(&out, api.DNSStatus{TLD: "test", WildcardProblem: "something is off"})
	hosts := strings.Contains(out.String(), "hosts file")
	if hosts != (runtime.GOOS == "windows") || !strings.Contains(out.String(), "something is off") {
		t.Fatalf("on %s: %q", runtime.GOOS, out.String())
	}
}

func TestTheGoShimRunsTheUsersGoOrFlocks(t *testing.T) {
	root, own := t.TempDir(), t.TempDir()
	s := &state{root: root, cfg: withDefaults()}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Without the Go the tests are run with.
	before := golang.UsualDirs
	t.Cleanup(func() { golang.UsualDirs = before })
	golang.UsualDirs = nil
	t.Setenv("GOROOT", "")
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+own)

	// Go is only installed without asking for the Laravel CLI.
	var missing *goMissingError
	t.Setenv(laravelCLIEnv, "")
	if _, _, _, err := resolveTool(s, t.TempDir(), "go", []string{"version"}); !errors.As(err, &missing) {
		t.Fatalf("go without Go: %v", err)
	} else if installed, installErr := installMissingRust(context.Background(), s, err); installed || installErr != nil {
		t.Fatalf("Go was installed for a plain go: %v, %v", installed, installErr)
	}

	flocks := filepath.Join(root, "go", "1.27.3", "bin", "go"+exe)
	write(flocks)
	if path, argv, _, err := resolveTool(s, t.TempDir(), "go", []string{"version"}); err != nil || path != flocks || len(argv) != 2 {
		t.Fatalf("Flock's go: %q %v %v", path, argv, err)
	}
	// Their own comes first.
	write(filepath.Join(own, "gofmt"+exe))
	if path, _, _, err := resolveTool(s, t.TempDir(), "gofmt", nil); err != nil || path != filepath.Join(own, "gofmt"+exe) {
		t.Fatalf("their gofmt: %q %v", path, err)
	}
}

func TestTheLaravelShimRunsOnlyFlocksLaravelCLI(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	s := &state{root: root, cfg: withDefaults()}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Another laravel on PATH (Composer's installer) isn't run in its place: it knows no Rust apps.
	write(filepath.Join(other, "laravel"+exe))
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+other)
	t.Setenv("CARGO_HOME", t.TempDir())

	var missing *rustMissingError
	if _, _, _, err := resolveTool(s, t.TempDir(), "laravel", []string{"new"}); !errors.As(err, &missing) || missing.tool != "laravel" {
		t.Fatalf("laravel without Flock's Laravel CLI: %v", err)
	}
	// Rust is only installed without asking for the Laravel CLI.
	t.Setenv(laravelCLIEnv, "")
	if _, _, _, err := resolveTool(s, t.TempDir(), "cargo", nil); !errors.As(err, &missing) {
		t.Fatalf("cargo without Rust: %v", err)
	} else if installed, installErr := installMissingRust(context.Background(), s, err); installed || installErr != nil {
		t.Fatalf("Rust was installed for a plain cargo: %v, %v", installed, installErr)
	}

	cli := filepath.Join(root, "laravel-cli", "0.3.0", "laravel"+exe)
	write(cli)
	path, argv, env, err := resolveTool(s, t.TempDir(), "laravel", []string{"new", "app", "--rust"})
	if err != nil || path != cli || len(argv) != 4 || !slices.Contains(env, laravelCLIEnv+"=1") {
		t.Fatalf("laravel: %q %v %v %v", path, argv, env, err)
	}
}
