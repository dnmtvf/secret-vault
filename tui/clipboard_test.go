package main

import "testing"

func TestFakeClipboardRecordsSets(t *testing.T) {
	f := &FakeClipboard{}
	if err := f.Set("hello"); err != nil {
		t.Fatal(err)
	}
	if f.Content != "hello" || f.Sets != 1 {
		t.Fatalf("got %+v", f)
	}
	if err := f.Set(""); err != nil { // the auto-clear write
		t.Fatal(err)
	}
	if f.Content != "" || f.Sets != 2 {
		t.Fatalf("got %+v", f)
	}
}
