package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// TestDownloadsSendNosniff pins finding #19: the mail raw download, the mail
// attachment download and the dumps header are served with sender-controlled
// or HTML content, so all three must carry X-Content-Type-Options: nosniff.
// Without it a browser pointed at the TCP API can sniff an attachment into
// HTML in the API origin.
func TestDownloadsSendNosniff(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "mail", "app", "1-000001.eml")
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	raw := "From: a@app.test\r\nSubject: Hi\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/html\r\n\r\n<b>hi</b>\r\n" +
		"--b\r\nContent-Type: text/html\r\nContent-Disposition: attachment; filename=\"x.html\"\r\n\r\n<script>alert(1)</script>\r\n--b--\r\n"
	_ = os.WriteFile(path, []byte(raw), 0o600)

	headerPath := filepath.Join(root, "dumps", "header.html")
	_ = os.MkdirAll(filepath.Dir(headerPath), 0o700)
	_ = os.WriteFile(headerPath, []byte("<style>.sf-dump{}</style>"), 0o600)

	srv := serve(t, &fakeBackend{root: root}, "")

	for _, url := range []string{
		"/v1/mail/1-000001/raw",
		"/v1/mail/1-000001/attachments/0",
		"/v1/dumps/header",
	} {
		resp, _ := call(t, "GET", srv.URL+url, "", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", url, resp.StatusCode)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q, want nosniff", url, got)
		}
	}
}
