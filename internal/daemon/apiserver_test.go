package daemon

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestNewAPIServerTimeouts pins the timeout set both daemon API servers are
// built with (finding: the servers set only ReadHeaderTimeout, so a body
// trickled in slowly pinned a connection indefinitely). Run builds the unix
// and the TCP server through newAPIServer, so this covers both.
func TestNewAPIServerTimeouts(t *testing.T) {
	srv := newAPIServer(http.NotFoundHandler())
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s (the value the servers already had)", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 30*time.Second {
		t.Errorf("ReadTimeout = %v, want 30s", srv.ReadTimeout)
	}
	if srv.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %v, want 60s", srv.IdleTimeout)
	}
	// The write deadline must clear the longest legitimate API operation:
	// version installs and updates run up to 10 minutes (see the client
	// timeouts in internal/api), so a shorter WriteTimeout would cut them off
	// mid-answer.
	if srv.WriteTimeout <= 10*time.Minute {
		t.Errorf("WriteTimeout = %v, want more than the 10m longest API operation", srv.WriteTimeout)
	}
}

// TestNewAPIServerServes checks the built server actually answers through its
// handler, not just that the fields are set.
func TestNewAPIServerServes(t *testing.T) {
	srv := newAPIServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	ts := httptest.NewUnstartedServer(srv.Handler)
	ts.Config = srv
	ts.Start()
	defer ts.Close()

	resp, err := http.Get(ts.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("got %d %q, want 200 %q", resp.StatusCode, body, "ok")
	}
}
