package mail

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Message is the summary of a caught email.
type Message struct {
	ID      string    `json:"id"`
	Inbox   string    `json:"inbox"`
	From    string    `json:"from"`
	To      []string  `json:"to"`
	Subject string    `json:"subject"`
	Date    time.Time `json:"date"`
	Size    int64     `json:"size"`
	Path    string    `json:"path"`
}

// List returns every caught message across all inboxes, newest first.
func List(dir string) ([]Message, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*", "*.eml"))
	if err != nil {
		return nil, err
	}

	messages := make([]Message, 0, len(paths))
	for _, path := range paths {
		msg, err := read(path)
		if err != nil {
			continue
		}
		messages = append(messages, msg)
	}

	sort.Slice(messages, func(i, j int) bool { return messages[i].ID > messages[j].ID })

	return messages, nil
}

// Clear deletes all messages in inbox, or in every inbox when inbox is empty.
func Clear(dir, inbox string) error {
	if inbox == "" {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() {
				if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
					return err
				}
			}
		}
		return nil
	}

	return os.RemoveAll(filepath.Join(dir, InboxName(inbox)))
}

// enforceQuota trims the store back under its caps after a message lands in
// inboxDir: the inbox keeps its newest MaxMessagesPerInbox messages, and the
// store as a whole drops its oldest messages while it exceeds MaxStoreBytes.
// Message file names are timestamp IDs, so name order is age order.
func enforceQuota(root, inboxDir string) error {
	paths, err := inboxMessages(inboxDir)
	if err != nil {
		return err
	}
	for len(paths) > MaxMessagesPerInbox {
		if err := removeMessage(paths[0]); err != nil {
			return err
		}
		paths = paths[1:]
	}
	return trimStoreBytes(root)
}

// inboxMessages returns the stored message paths in one inbox, oldest first.
func inboxMessages(inboxDir string) ([]string, error) {
	entries, err := os.ReadDir(inboxDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".eml") {
			paths = append(paths, filepath.Join(inboxDir, e.Name()))
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// trimStoreBytes drops the oldest messages across all inboxes until the
// store fits MaxStoreBytes.
func trimStoreBytes(root string) error {
	paths, err := filepath.Glob(filepath.Join(root, "*", "*.eml"))
	if err != nil {
		return err
	}
	sort.Slice(paths, func(i, j int) bool { return filepath.Base(paths[i]) < filepath.Base(paths[j]) })

	sizes := make([]int64, len(paths))
	var total int64
	for i, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			continue // vanished mid-scan (Clear, another trim); skip it
		}
		sizes[i] = info.Size()
		total += info.Size()
	}
	for total > MaxStoreBytes && len(paths) > 0 {
		if err := removeMessage(paths[0]); err != nil {
			return err
		}
		total -= sizes[0]
		paths, sizes = paths[1:], sizes[1:]
	}
	return nil
}

// removeMessage deletes a stored message, tolerating a concurrent removal.
func removeMessage(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func read(path string) (Message, error) {
	f, err := os.Open(path)
	if err != nil {
		return Message{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return Message{}, err
	}

	msg := Message{
		ID:    strings.TrimSuffix(filepath.Base(path), ".eml"),
		Inbox: filepath.Base(filepath.Dir(path)),
		Size:  info.Size(),
		Path:  path,
		Date:  info.ModTime(),
	}

	parsed, err := mail.ReadMessage(f)
	if err != nil {
		return msg, nil // keep unparseable mail visible rather than hiding it
	}

	h := parsed.Header
	msg.Subject = decodeHeader(h.Get("Subject"))
	if date, err := h.Date(); err == nil {
		msg.Date = date
	}

	parser := mail.AddressParser{WordDecoder: wordDecoder}
	if from, err := parser.Parse(h.Get("From")); err == nil {
		msg.From = formatAddress(from)
	} else {
		msg.From = decodeHeader(h.Get("From"))
	}
	if to, err := parser.ParseList(h.Get("To")); err == nil {
		for _, a := range to {
			msg.To = append(msg.To, formatAddress(a))
		}
	}

	return msg, nil
}

func formatAddress(a *mail.Address) string {
	if a.Name == "" {
		return a.Address
	}
	return a.Name + " <" + a.Address + ">"
}

var wordDecoder = &mime.WordDecoder{CharsetReader: charsetReader}

// decodeHeader decodes RFC 2047 encoded words, falling back to the raw value.
func decodeHeader(value string) string {
	decoded, err := wordDecoder.DecodeHeader(value)
	if err != nil {
		return value
	}
	return decoded
}

// charsetReader handles the charsets mime doesn't decode itself (it covers utf-8, us-ascii and iso-8859-1).
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "latin1", "windows-1252", "cp1252":
		data, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		runes := make([]rune, len(data))
		for i, b := range data {
			runes[i] = rune(b)
		}
		return bytes.NewReader([]byte(string(runes))), nil
	}
	return nil, fmt.Errorf("unsupported charset %q", charset)
}
