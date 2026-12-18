package mcpclients

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Concurrent writeFile calls to the same path (two flock processes registering
// at once, e.g. the CLI and the app) must not fail or leave a torn file: the
// fixed temp name path + ".flock-tmp" is shared by all of them.
func TestWriteFileConcurrentSamePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")

	payloads := [][]byte{
		[]byte(`{"mcpServers":{"flock":{"command":"flock","args":["mcp"]}}}`),
		[]byte(`{"mcpServers":{"flock":{"command":"/a/much/longer/path/to/flock","args":["mcp"]},"other":{"command":"x","args":[]}}}`),
	}

	const writers = 8
	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 50 {
				if err := writeFile(path, payloads[(i+j)%len(payloads)]); err != nil {
					errs[i] = err
					return
				}
			}
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("writer %d: writeFile failed: %v", i, err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payloads[0]) && !bytes.Equal(got, payloads[1]) {
		t.Fatalf("final file is neither payload (torn write): %q", got)
	}
	fmt.Println("final file intact")
}
