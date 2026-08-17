package main

import (
	"time"

	"golang.design/x/clipboard"
)

// clearAfter is how long a copied secret stays in the clipboard.
const clearAfter = 45 * time.Second

// Clipboard abstracts the system clipboard so tests can inject a fake.
type Clipboard interface {
	Set(content string) error
}

type realClipboard struct{}

func NewClipboard() Clipboard {
	if err := clipboard.Init(); err != nil {
		// Headless environment (tests/SSH): fall back to a no-op that
		// reports the failure on first Set.
		return failingClipboard{err}
	}
	return realClipboard{}
}

func (realClipboard) Set(content string) error {
	clipboard.Write(clipboard.FmtText, []byte(content))
	return nil
}

type failingClipboard struct{ initErr error }

func (f failingClipboard) Set(string) error { return f.initErr }

// FakeClipboard is the test double.
type FakeClipboard struct {
	Content string
	Sets    int
}

func (f *FakeClipboard) Set(content string) error {
	f.Content = content
	f.Sets++
	return nil
}
