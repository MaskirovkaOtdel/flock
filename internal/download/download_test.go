package download

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFileSHA1(t *testing.T) {
	body := []byte("the archive")
	sum := sha1.Sum(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(srv.Close)
	dest := filepath.Join(t.TempDir(), "latest.tar.gz")

	if err := FileSHA1(context.Background(), nil, srv.URL+"/latest.tar.gz", dest, hex.EncodeToString(sum[:]), nil); err != nil {
		t.Fatalf("matching SHA-1: %v", err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != string(body) {
		t.Fatalf("downloaded file = %q, %v", got, err)
	}

	other := sha1.Sum([]byte("something else"))
	if err := FileSHA1(context.Background(), nil, srv.URL+"/latest.tar.gz", dest, hex.EncodeToString(other[:]), nil); err == nil {
		t.Fatal("expected a mismatched SHA-1 to be refused")
	}
}
