package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

var errTest = errors.New("boom")

func testModel() model {
	return newModel(NewBackend(), &FakeClipboard{})
}

func key(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestEntriesPopulateList(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "test api"}, {Name: "bs", Desc: "creds"}})
	m = updated.(model)
	if m.list.VisibleItems()[0].(item).Name != "api" {
		t.Fatalf("items=%v", m.list.VisibleItems())
	}
}

func TestQuitKey(t *testing.T) {
	m := testModel()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected quit cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected QuitMsg")
	}
}

func TestErrMsgSetsStatus(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(errMsg{err: errTest})
	m = updated.(model)
	if !strings.Contains(m.status, "boom") {
		t.Fatalf("status=%q", m.status)
	}
}

func TestViewShowsStatus(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	m.status = "hello-status"
	if !strings.Contains(m.View(), "hello-status") {
		t.Fatalf("view missing status")
	}
}
