package postgres

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// hostileMessage returns a message header (kind plus length field) with no body
// behind it: a peer that sends one of these is not a real server.
func hostileMessage(kind byte, size uint32) []byte {
	msg := []byte{kind}
	return binary.BigEndian.AppendUint32(msg, size)
}

func TestReadUntilReadyRejectsInvalidMessageSize(t *testing.T) {
	// Sizes below 4 are impossible (the length field counts itself) and made
	// size-4 wrap to a ~4 GiB allocation; sizes above the bound did the same
	// by being trusted directly.
	for _, size := range []uint32{0, 1, 3, maxMessageSize + 1, 0xFFFFFFFF} {
		r := bufio.NewReader(bytes.NewReader(hostileMessage('S', size)))
		if _, err := readUntilReady(r); err == nil || !strings.Contains(err.Error(), "invalid message size") {
			t.Errorf("size %d: got error %v, want invalid message size", size, err)
		}
	}
}

func TestReadUntilReadyReadsRows(t *testing.T) {
	var stream []byte
	stream = append(stream, message('R', binary.BigEndian.AppendUint32(nil, 0))...) // AuthenticationOk

	row := binary.BigEndian.AppendUint16(nil, 1) // one column
	row = binary.BigEndian.AppendUint32(row, uint32(len("postgres")))
	row = append(row, "postgres"...)
	stream = append(stream, message('D', row)...)

	stream = append(stream, message('Z', []byte("I"))...) // ReadyForQuery

	rows, err := readUntilReady(bufio.NewReader(bytes.NewReader(stream)))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0] != "postgres" {
		t.Errorf("got rows %v, want [postgres]", rows)
	}
}

func TestReadUntilReadyAcceptsLargeRow(t *testing.T) {
	// A legitimate message well above the kilobyte norm but under the bound
	// must still be read.
	value := bytes.Repeat([]byte("a"), 1<<20)

	row := binary.BigEndian.AppendUint16(nil, 1)
	row = binary.BigEndian.AppendUint32(row, uint32(len(value)))
	row = append(row, value...)

	var stream []byte
	stream = append(stream, message('D', row)...)
	stream = append(stream, message('Z', []byte("I"))...)

	rows, err := readUntilReady(bufio.NewReader(bytes.NewReader(stream)))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0] != string(value) {
		t.Errorf("got %d rows, want the 1 MiB value back", len(rows))
	}
}
