package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func fillForm(f formModel, name, desc, body string) formModel {
	f.name.SetValue(name)
	f.desc.SetValue(desc)
	f.body.SetValue(body)
	return f
}

func TestFormSubmit(t *testing.T) {
	f := fillForm(newAddForm(), "api", "d", "the-body")
	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("expected submit cmd")
	}
	msg, ok := cmd().(formSubmitMsg)
	if !ok || msg.editing || msg.name != "api" || msg.desc != "d" || msg.body != "the-body" {
		t.Fatalf("msg=%+v", cmd())
	}
}

func TestFormValidation(t *testing.T) {
	f := fillForm(newAddForm(), "BAD NAME", "d", "body")
	updated, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	f = updated
	if cmd != nil || !strings.Contains(f.err, "invalid name") {
		t.Fatalf("cmd=%v err=%q", cmd, f.err)
	}
	f = fillForm(newAddForm(), "ok", "", "body")
	updated, cmd = f.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	f = updated
	if cmd != nil || !strings.Contains(f.err, "description") {
		t.Fatalf("cmd=%v err=%q", cmd, f.err)
	}
}

func TestFormCancel(t *testing.T) {
	f := newAddForm()
	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if _, ok := cmd().(formCancelMsg); !ok {
		t.Fatalf("expected formCancelMsg")
	}
}

func TestEditFormPrefilledAndNameLocked(t *testing.T) {
	f := newEditForm("api", "old desc", "old body")
	if f.name.Value() != "api" || f.desc.Value() != "old desc" || f.body.Value() != "old body" {
		t.Fatalf("prefill failed: %+v", f)
	}
	if !f.editing {
		t.Fatal("editing should be true")
	}
	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	msg := cmd().(formSubmitMsg)
	if !msg.editing || msg.name != "api" {
		t.Fatalf("msg=%+v", msg)
	}
}
