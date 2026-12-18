package capture

import (
	"bufio"
	"encoding/json"
	"errors"
	"log"
	"net"
	"slices"
	"sync"
	"time"

	"flock/internal/dumps"
)

// maxLine is the longest line the collector reads: a dump of a large structure renders
// big, but one line may not pin tens of megabytes per connection. A longer line is
// dropped and reading continues with the next one.
const maxLine = 8 << 20

// readTimeout bounds how long a connection may take to deliver one line, and how long
// it may sit idle between lines. A sender that stalls past it is dropped; the agent
// reconnects on its next send. The mail catcher uses the same minute.
var readTimeout = time.Minute

// maxConns bounds the connections served at once, so a runaway sender cannot grow
// goroutines and buffers without limit. Legitimate agents hold one connection per
// PHP process, far below this.
var maxConns = 128

// Collector receives the agent's JSON lines on a loopback TCP port and stores them.
type Collector struct {
	root string
	ln   net.Listener

	mu    sync.Mutex
	conns map[net.Conn]struct{}
}

// Listen starts a collector on addr (e.g. "127.0.0.1:9913") that stores under root.
func Listen(root, addr string) (*Collector, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	c := &Collector{root: root, ln: ln, conns: map[net.Conn]struct{}{}}
	go c.serve()
	return c, nil
}

// Addr is the address the collector listens on.
func (c *Collector) Addr() string { return c.ln.Addr().String() }

// Close stops listening and drops open connections.
func (c *Collector) Close() error {
	err := c.ln.Close()
	c.mu.Lock()
	for conn := range c.conns {
		_ = conn.Close()
	}
	c.mu.Unlock()
	return err
}

func (c *Collector) serve() {
	for {
		conn, err := c.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		c.mu.Lock()
		if len(c.conns) >= maxConns {
			c.mu.Unlock()
			_ = conn.Close() // over the cap: refuse, the agent retries later
			continue
		}
		c.conns[conn] = struct{}{}
		c.mu.Unlock()
		go c.read(conn)
	}
}

// line is what the agent sends: an Event, or a dump with the fields of dumps.Entry.
type line struct {
	Event
	Label *string `json:"label"`
	Text  string  `json:"text"`
	HTML  string  `json:"html"`
}

func (c *Collector) read(conn net.Conn) {
	defer func() {
		c.mu.Lock()
		delete(c.conns, conn)
		c.mu.Unlock()
		_ = conn.Close()
	}()

	r := bufio.NewReaderSize(conn, 64<<10)
	for {
		raw, tooLong, err := readLine(conn, r)
		if len(raw) > 0 && !tooLong {
			var l line
			if err := json.Unmarshal(raw, &l); err != nil {
				continue
			}
			if err := c.store(l); err != nil {
				log.Printf("capture: %v", err)
			}
		}
		if err != nil {
			return
		}
	}
}

// readLine reads one newline-terminated line, returning bufio.ErrBufferFull-sized
// fragments until the line ends. A line longer than maxLine is reported as tooLong and
// its remaining fragments are discarded, so the connection stays usable for the next
// line. The whole line must arrive within readTimeout of its start; a trailing line
// without a newline is returned with io.EOF.
func readLine(conn net.Conn, r *bufio.Reader) (line []byte, tooLong bool, err error) {
	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	for {
		frag, ferr := r.ReadSlice('\n')
		if !tooLong {
			line = append(line, frag...)
			tooLong = len(line) > maxLine
			if tooLong {
				line = nil // free the fragments; only the discard matters now
			}
		}
		switch {
		case ferr == nil:
			return line, tooLong, nil
		case errors.Is(ferr, bufio.ErrBufferFull):
			continue
		default: // io.EOF or a read error (a passed deadline included)
			return line, tooLong, ferr
		}
	}
}

func (c *Collector) store(l line) error {
	switch {
	case l.Kind == "dump":
		return dumps.Append(c.root, dumps.Entry{
			Time: l.Time, Label: l.Label, Source: l.Source, Request: l.Request, CommandLine: l.CommandLine,
			Group: l.Group, Text: l.Text, HTML: l.HTML,
		})
	case l.Kind == "dump_header":
		return dumps.SetHeader(c.root, l.HTML)
	case slices.Contains(Kinds, l.Kind):
		return Append(c.root, l.Event)
	}
	return nil // a kind from a newer agent
}
