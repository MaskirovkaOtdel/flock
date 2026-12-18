package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// shortDir is a temp dir with a short path: a socket's path is limited.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "flk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// serveTCP starts the handler on a loopback TCP listener, like the daemon's second
// API listener, and returns its URL.
func serveTCP(t *testing.T, handler http.Handler) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Close() })
	return "http://" + listener.Addr().String()
}

// serveUnix starts the handler on a unix socket and returns the socket path.
func serveUnix(t *testing.T, handler http.Handler) string {
	t.Helper()
	socket := filepath.Join(shortDir(t), "s")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Close() })
	return socket
}

func TestReadInfoRoundTrip(t *testing.T) {
	root := t.TempDir()
	token, err := WriteInfo(root, "http://127.0.0.1:53531")
	if err != nil {
		t.Fatal(err)
	}
	info, err := ReadInfo(root)
	if err != nil {
		t.Fatal(err)
	}
	if info.URL != "http://127.0.0.1:53531" || info.Token != token {
		t.Fatalf("ReadInfo = %+v, want the URL and token WriteInfo wrote", info)
	}
	if _, err := ReadInfo(t.TempDir()); err == nil {
		t.Fatal("ReadInfo without api.json: want an error")
	}
}

// A packaged (MSIX) process cannot dial the socket, so the client must reach the
// daemon over the loopback TCP listener api.json publishes, with its token.
func TestFallbackClientReachesTheDaemonOverTCP(t *testing.T) {
	root := t.TempDir()
	backend := &fakeBackend{root: root}

	const token = "test-token"
	url := serveTCP(t, NewHandler(backend, token))
	data, err := json.Marshal(Info{URL: url, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(InfoFile(root), data, 0o600); err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(shortDir(t), "missing.sock")
	client := NewFallbackClient(socket, root)
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status over the TCP fallback: %v", err)
	}
}

// While the socket answers it stays the route: the TCP address in api.json is only
// dialled after a socket dial error.
func TestFallbackClientPrefersTheSocket(t *testing.T) {
	root := t.TempDir()
	backend := &fakeBackend{root: root}
	socket := serveUnix(t, NewHandler(backend, ""))

	// api.json points at a port nothing serves: any TCP attempt would fail.
	if _, err := WriteInfo(root, "http://127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
	client := NewFallbackClient(socket, root)
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status over the socket: %v", err)
	}
}

// Without api.json the fallback client is a plain socket client, so a daemon that
// is not running still reports as not running.
func TestFallbackClientWithoutInfo(t *testing.T) {
	root := t.TempDir()
	socket := filepath.Join(shortDir(t), "missing.sock")
	client := NewFallbackClient(socket, root)
	if _, err := client.Status(context.Background()); !errors.Is(err, ErrDaemonNotRunning) {
		t.Fatalf("Status = %v, want ErrDaemonNotRunning", err)
	}
}
