package node

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"flock/internal/binaries"
)

func TestUninstallAndRemoveOlder(t *testing.T) {
	root := t.TempDir()
	for _, v := range []string{"22.20.0", "22.21.0", "20.19.5"} {
		if err := os.MkdirAll(filepath.Join(Dir(root), v), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	RemoveOlder(root, "22.21.0")
	if got, _ := Installed(root); !slices.Equal(got, []string{"22.21.0", "20.19.5"}) {
		t.Fatalf("after RemoveOlder: %v", got)
	}
	if err := Uninstall(root, "22"); err != nil {
		t.Fatal(err)
	}
	if got, _ := Installed(root); !slices.Equal(got, []string{"20.19.5"}) {
		t.Fatalf("after Uninstall: %v", got)
	}
}

func TestLatestLTSIsTheNewestMajorWhoseNewestReleaseIsLTS(t *testing.T) {
	platform := binaries.Platform()
	if platform == "" {
		t.Skip("no packages for this platform")
	}
	release := func(lts bool) map[string]binaries.Entry {
		return map[string]binaries.Entry{platform: {Build: 1, URL: "u", SHA256: "s", LTS: lts}}
	}
	m := &binaries.Manifest{Packages: map[string]map[string]map[string]binaries.Entry{Package: {
		"14.21.3": release(true), // older than MinimumMajor
		"22.23.3": release(true),
		"24.22.0": release(true),
		"25.9.0":  release(false),
		"26.1.0":  release(false), // Current: not LTS yet
	}}}
	if got := LatestLTS(m); got != "24" {
		t.Errorf("got %q, want 24", got)
	}
	// 26's first LTS release makes it the newest LTS line.
	m.Packages[Package]["26.2.0"] = release(true)
	if got := LatestLTS(m); got != "26" {
		t.Errorf("after 26 went LTS: got %q, want 26", got)
	}
	if got := LatestLTS(nil); got != "" {
		t.Errorf("no manifest: got %q", got)
	}
}

func TestLinesCarryTheManifestLifecycle(t *testing.T) {
	platform := binaries.Platform()
	if platform == "" {
		t.Skip("no packages for this platform")
	}
	release := map[string]binaries.Entry{platform: {Build: 1, URL: "u", SHA256: "s", LTS: true}}
	m := &binaries.Manifest{
		Packages: map[string]map[string]map[string]binaries.Entry{Package: {"22.23.3": release, "24.22.0": release}},
		Lines: map[string]map[string]binaries.LineInfo{Package: {
			"22": {LTS: true, Codename: "Jod", Support: "2025-10-21", EOL: "2027-04-30"},
		}},
	}
	lines := Lines(m)
	if len(lines) != 2 {
		t.Fatalf("lines %+v", lines)
	}
	byMajor := map[string]Line{}
	for _, l := range lines {
		byMajor[l.Major] = l
	}
	if got := byMajor["22"]; got.Codename != "Jod" || got.Support != "2025-10-21" || got.EOL != "2027-04-30" || !got.LTS {
		t.Errorf("22 lifecycle: got %+v", got)
	}
	if got := byMajor["24"]; got.Codename != "" || got.EOL != "" {
		t.Errorf("24 has no lines entry but carries lifecycle data: %+v", got)
	}
}
