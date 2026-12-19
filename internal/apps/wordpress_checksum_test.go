package apps

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serveWordPressBadChecksum serves a WordPress-shaped archive whose .sha1 sidecar is wrong,
// missing or malformed, as named by sidecar: "wrong", "missing" or "malformed".
func serveWordPressBadChecksum(t *testing.T, sidecar string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := "<?php\n"
	if err := tw.WriteHeader(&tar.Header{Name: "wordpress/index.php", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sha1") {
			switch sidecar {
			case "wrong":
				other := sha1.Sum([]byte("not the archive"))
				_, _ = w.Write([]byte(hex.EncodeToString(other[:])))
			case "missing":
				w.WriteHeader(http.StatusNotFound)
			case "malformed":
				_, _ = w.Write([]byte("not a checksum"))
			}
			return
		}
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(srv.Close)
	old := WordPressURL
	WordPressURL = srv.URL + "/latest.tar.gz"
	t.Cleanup(func() { WordPressURL = old })
}

// The WordPress archive is only installed after it matches the SHA-1 wordpress.org publishes
// beside it: a wrong, missing or malformed one refuses the download instead of skipping
// verification, and nothing is published.
func TestWordPressChecksumRefusals(t *testing.T) {
	for _, sidecar := range []string{"wrong", "missing", "malformed"} {
		t.Run(sidecar, func(t *testing.T) {
			serveWordPressBadChecksum(t, sidecar)
			dir := filepath.Join(t.TempDir(), "blog")
			err := (wordpress{}).Create(context.Background(), Job{Dir: dir})
			if err == nil {
				t.Fatalf("expected the %s checksum to refuse the download", sidecar)
			}
			if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
				t.Fatalf("expected nothing published with a %s checksum, got %v", sidecar, statErr)
			}
		})
	}
}
