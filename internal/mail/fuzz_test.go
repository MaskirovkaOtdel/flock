package mail

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzLoadParse fuzzes stored-message parsing (load/Parse) and the store's
// header summary read.
func FuzzLoadParse(f *testing.F) {
	f.Add([]byte("From: a@b.test\r\nTo: c@d.test\r\nSubject: hi\r\n\r\nbody\r\n"))
	f.Add([]byte("From: a@b.test\r\nContent-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nContent-Type: text/plain\r\n\r\nhi\r\n--x--\r\n"))
	f.Add([]byte("Subject: =?utf-8?b?aGVsbG8=?=\r\n\r\n"))
	f.Add([]byte("\x00\x01\x02"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "msg.eml")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, _ = load(path)
		_, _ = Parse(Message{Path: path})
		_, _ = read(path)
	})
}

// FuzzDecodeHeader fuzzes RFC 2047 encoded-word header decoding.
func FuzzDecodeHeader(f *testing.F) {
	f.Add("=?utf-8?q?hello_world?=")
	f.Add("=?bogus?x?abc?=")
	f.Add("plain")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		_ = decodeHeader(s)
	})
}
