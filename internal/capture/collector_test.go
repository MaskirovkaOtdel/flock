package capture

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"flock/internal/dumps"
)

func dial(t *testing.T, c *Collector) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", c.Addr())
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A line past maxLine is dropped whole, and the same connection keeps working:
// the agent must not lose the rest of a request over one huge dump.
func TestCollectorDropsOversizedLineAndKeepsReading(t *testing.T) {
	root := t.TempDir()
	c, err := Listen(root, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	conn := dial(t, c)
	defer conn.Close()
	if _, err := conn.Write([]byte(strings.Repeat("x", maxLine+1) + "\n")); err != nil {
		t.Fatal(err)
	}
	lines := `{"kind":"dump","group":"g1","text":"after","html":"<pre>after</pre>"}` + "\n" +
		`{"kind":"query","group":"g1","sql":"select 1"}` + "\n"
	if _, err := conn.Write([]byte(lines)); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the dump after the oversized line", func() bool {
		ds, _ := dumps.List(root)
		return len(ds) == 1
	})
	ds, _ := dumps.List(root)
	if ds[0].Text != "after" {
		t.Errorf("stored dump text = %q, want the line after the oversized one", ds[0].Text)
	}
	waitFor(t, "the event after the oversized line", func() bool { return Count(root) == 1 })
}

// A sender that starts a line and then stalls is dropped when readTimeout passes;
// the collector keeps serving everyone else. The server closing the connection is
// the signal - the client read deadline is only a fail-safe.
func TestCollectorDropsStalledSender(t *testing.T) {
	old := readTimeout
	readTimeout = 100 * time.Millisecond
	defer func() { readTimeout = old }()

	root := t.TempDir()
	c, err := Listen(root, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	stalled := dial(t, c)
	defer stalled.Close()
	if _, err := stalled.Write([]byte(`{"kind":"query"`)); err != nil { // no newline, then silence
		t.Fatal(err)
	}
	_ = stalled.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := stalled.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("stalled connection: read error = %v, want EOF (server dropped it)", err)
	}

	conn := dial(t, c)
	defer conn.Close()
	if _, err := conn.Write([]byte(`{"kind":"query","group":"g1","sql":"select 1"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "an event on a fresh connection", func() bool { return Count(root) == 1 })
}

// Beyond maxConns the collector refuses new connections until a slot frees.
func TestCollectorCapsConnections(t *testing.T) {
	old := maxConns
	maxConns = 2
	defer func() { maxConns = old }()

	root := t.TempDir()
	c, err := Listen(root, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	held1 := dial(t, c)
	defer held1.Close()
	held2 := dial(t, c)
	defer held2.Close()

	refused := dial(t, c)
	defer refused.Close()
	_ = refused.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := refused.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("over-cap connection: read error = %v, want EOF (server refused it)", err)
	}

	// Free a slot; a later connection is served again. The server notices the
	// closed connection asynchronously, so retry until an event lands.
	held1.Close()
	waitFor(t, "an event after a slot freed", func() bool {
		conn, err := net.Dial("tcp", c.Addr())
		if err != nil {
			return false
		}
		defer conn.Close()
		_, _ = conn.Write([]byte(`{"kind":"query","group":"g1","sql":"select 1"}` + "\n"))
		deadline := time.Now().Add(200 * time.Millisecond)
		for Count(root) == 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		return Count(root) == 1
	})
}
