package postgres

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestReadUntilReadyRejectsMalformedAuthMessage(t *testing.T) {
	// An Authentication ('R') message must carry at least the 4-byte method
	// code. A peer that sends a shorter body - the extreme case is a length
	// field of exactly 4, which leaves an empty body - is not a real server,
	// and reading the code from the empty body panics.
	for _, body := range [][]byte{nil, {0}, {0, 0, 0}} {
		stream := message('R', body)
		_, err := readUntilReady(bufio.NewReader(bytes.NewReader(stream)))
		if err == nil || !strings.Contains(err.Error(), "malformed authentication message") {
			t.Errorf("body %d bytes: got error %v, want malformed authentication message", len(body), err)
		}
	}
}

func TestReadUntilReadyAcceptsAuthenticationOk(t *testing.T) {
	var stream []byte
	stream = append(stream, message('R', binary.BigEndian.AppendUint32(nil, 0))...) // AuthenticationOk
	stream = append(stream, message('Z', []byte("I"))...)                           // ReadyForQuery

	rows, err := readUntilReady(bufio.NewReader(bytes.NewReader(stream)))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Errorf("got rows %v, want none", rows)
	}
}
