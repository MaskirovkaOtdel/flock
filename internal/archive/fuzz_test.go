package archive

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzExtract fuzzes archive extraction path handling. The format is chosen
// by file name, so the seed's first bytes pick the extension: a leading PK
// runs the zip path, anything else the tar.gz path.
func FuzzExtract(f *testing.F) {
	// Minimal empty zip (end of central directory record).
	f.Add(append([]byte{'P', 'K', 5, 6}, make([]byte, 18)...))
	// gzip magic with garbage after it.
	f.Add([]byte{0x1f, 0x8b, 0x08, 0, 0, 0, 0, 0, 0, 3})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		name := "x.tar.gz"
		if len(data) >= 2 && data[0] == 'P' && data[1] == 'K' {
			name = "x.zip"
		}
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "out")
		if err := os.Mkdir(out, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = Extract(file, out)
	})
}
