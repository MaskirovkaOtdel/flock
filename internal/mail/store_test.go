package mail

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// writeStored writes a stored message file with the given ID and logical
// size (sparse, so large sizes cost no disk).
func writeStored(t *testing.T, inboxDir, id string, size int64) string {
	t.Helper()

	if err := os.MkdirAll(inboxDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(inboxDir, id+".eml")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if size > 0 {
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// storedID formats an ID like newID does, from a small sequence number so
// test messages always sort oldest.
func storedID(n int) string {
	return fmt.Sprintf("%019d-%06d", n, n)
}

func TestEnforceQuotaCapsInboxCount(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "default")

	for i := 1; i <= MaxMessagesPerInbox+5; i++ {
		writeStored(t, inboxDir, storedID(i), 0)
	}

	if err := enforceQuota(root, inboxDir); err != nil {
		t.Fatal(err)
	}

	paths, err := inboxMessages(inboxDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != MaxMessagesPerInbox {
		t.Fatalf("want %d messages kept, got %d", MaxMessagesPerInbox, len(paths))
	}
	if got := filepath.Base(paths[0]); got != storedID(6)+".eml" {
		t.Fatalf("oldest kept message is %q, want %q (the five oldest dropped)", got, storedID(6)+".eml")
	}
	if got := filepath.Base(paths[len(paths)-1]); got != storedID(MaxMessagesPerInbox+5)+".eml" {
		t.Fatalf("newest kept message is %q, want %q", got, storedID(MaxMessagesPerInbox+5)+".eml")
	}
}

func TestEnforceQuotaCapsStoreBytesAcrossInboxes(t *testing.T) {
	root := t.TempDir()
	inboxA := filepath.Join(root, "a")
	inboxB := filepath.Join(root, "b")

	// 3 x 200 MiB = 600 MiB, over the 500 MiB store cap; IDs interleave the
	// inboxes so the globally oldest message sits in inbox A.
	oldest := writeStored(t, inboxA, storedID(1), 200<<20)
	writeStored(t, inboxB, storedID(2), 200<<20)
	writeStored(t, inboxA, storedID(3), 200<<20)

	if err := enforceQuota(root, inboxB); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("oldest message still stored: %v", err)
	}
	paths, err := filepath.Glob(filepath.Join(root, "*", "*.eml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 {
		t.Fatalf("want 2 messages kept, got %d (%v)", len(paths), paths)
	}
}

func TestDeliveryEnforcesInboxCap(t *testing.T) {
	srv, dir := startServer(t)
	inboxDir := filepath.Join(dir, "default")

	for i := 1; i <= MaxMessagesPerInbox; i++ {
		writeStored(t, inboxDir, storedID(i), 0)
	}

	send(t, srv, nil, "one too many")

	messages, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != MaxMessagesPerInbox {
		t.Fatalf("want inbox capped at %d messages, got %d", MaxMessagesPerInbox, len(messages))
	}
	if messages[0].Subject != "one too many" {
		t.Fatalf("newest message is %q, want the just-delivered one kept", messages[0].Subject)
	}
}
