package main

import (
	"errors"
	"os"
	"path/filepath"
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

func TestEnterStartsCopy(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil {
		t.Fatal("expected copy cmd")
	}
	if !strings.Contains(m.status, "api") {
		t.Fatalf("status=%q", m.status)
	}
}

func TestCopyResultSetsClipboard(t *testing.T) {
	clip := &FakeClipboard{}
	m := newModel(NewBackend(), clip)
	updated, cmd := m.Update(copyResultMsg{name: "api", body: "secret"})
	m = updated.(model)
	if clip.Content != "secret" {
		t.Fatalf("clipboard=%q", clip.Content)
	}
	if cmd == nil {
		t.Fatal("expected auto-clear tick")
	}
	if !strings.Contains(m.status, "45s") {
		t.Fatalf("status=%q", m.status)
	}
}

func TestCopyErrorSetsStatusOnly(t *testing.T) {
	clip := &FakeClipboard{}
	m := newModel(NewBackend(), clip)
	updated, _ := m.Update(copyResultMsg{name: "api", err: errTest})
	m = updated.(model)
	if clip.Sets != 0 || !strings.Contains(m.status, "boom") {
		t.Fatalf("clip=%+v status=%q", clip, m.status)
	}
}

func TestAutoClear(t *testing.T) {
	clip := &FakeClipboard{}
	m := newModel(NewBackend(), clip)
	updated, _ := m.Update(copyResultMsg{name: "api", body: "secret"})
	m = updated.(model)
	seq := m.copySeq
	updated, _ = m.Update(clearMsg{seq: seq})
	m = updated.(model)
	if clip.Content != "" || !strings.Contains(m.status, "cleared") {
		t.Fatalf("clip=%+v status=%q", clip, m.status)
	}
}

func TestAddKeyOpensForm(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("a"))
	m = updated.(model)
	if m.screen != screenForm {
		t.Fatalf("screen=%v", m.screen)
	}
}

func TestDuplicateNameRejected(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("a"))
	m = updated.(model)
	updated, _ = m.Update(formSubmitMsg{name: "api", desc: "d", body: "x"})
	m = updated.(model)
	if m.screen != screenForm || !strings.Contains(m.status, "exists") {
		t.Fatalf("screen=%v status=%q", m.screen, m.status)
	}
}

func TestEditRenameCallsRenameThenEdit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VAULT_BIN", fakeVault(t, dir))
	t.Setenv("VAULT_FAKE_LOG", filepath.Join(dir, "calls.log"))
	m := newModel(NewBackend(), &FakeClipboard{})
	_, cmd := m.Update(formSubmitMsg{editing: true, origName: "api", name: "api2", desc: "d", body: "x"})
	if cmd == nil {
		t.Fatal("expected save cmd")
	}
	msg, ok := cmd().(writeResultMsg)
	if !ok || msg.err != nil {
		t.Fatalf("msg=%+v", msg)
	}
	if !strings.Contains(msg.verb, "renamed 'api' to 'api2'") {
		t.Fatalf("verb=%q", msg.verb)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	s := string(log)
	ri := strings.Index(s, "rename api api2")
	ei := strings.Index(s, "edit api2")
	if ri < 0 || ei < 0 || ri > ei {
		t.Fatalf("log=%q", s)
	}
}

func TestWriteResultReloadsList(t *testing.T) {
	m := testModel()
	updated, cmd := m.Update(writeResultMsg{verb: "added"})
	m = updated.(model)
	if cmd == nil || m.screen != screenList || !strings.Contains(m.status, "added") {
		t.Fatalf("screen=%v status=%q", m.screen, m.status)
	}
}

func TestWriteResultErrorFromConfirmReturnsToList(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("d"))
	m = updated.(model)
	updated, _ = m.Update(writeResultMsg{verb: "removed 'api'", err: errTest})
	m = updated.(model)
	if m.screen != screenList || !strings.Contains(m.status, "boom") {
		t.Fatalf("screen=%v status=%q", m.screen, m.status)
	}
}

func TestWriteResultErrorOnFormPreservesState(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("a"))
	m = updated.(model)
	m.form.name.SetValue("newentry")
	m.form.desc.SetValue("typed desc")
	updated, _ = m.Update(writeResultMsg{verb: "added", err: errTest})
	m = updated.(model)
	if m.screen != screenForm || !strings.Contains(m.status, "boom") {
		t.Fatalf("screen=%v status=%q", m.screen, m.status)
	}
	if m.form.name.Value() != "newentry" || m.form.desc.Value() != "typed desc" {
		t.Fatalf("form state lost: name=%q desc=%q", m.form.name.Value(), m.form.desc.Value())
	}
}

// A failed clipboard write must not bump copySeq: the previous copy's
// auto-clear tick is still live and must clear the old content on schedule.
func TestFailedCopyKeepsPreviousTickLive(t *testing.T) {
	clip := &FakeClipboard{}
	m := newModel(NewBackend(), clip)
	updated, _ := m.Update(copyResultMsg{name: "a", body: "first"})
	m = updated.(model)
	seq := m.copySeq
	broken := failingClipboard{errTest}
	m.clip = broken
	updated, _ = m.Update(copyResultMsg{name: "b", body: "second"})
	m = updated.(model)
	if m.copySeq != seq || !strings.Contains(m.status, "clipboard error") {
		t.Fatalf("copySeq=%d status=%q", m.copySeq, m.status)
	}
	m.clip = clip // restore so the clear write lands
	updated, _ = m.Update(clearMsg{seq: seq})
	m = updated.(model)
	if clip.Content != "" || !strings.Contains(m.status, "cleared") {
		t.Fatalf("clip=%+v status=%q", clip, m.status)
	}
}

func TestFormScreenShowsStatus(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("a"))
	m = updated.(model)
	updated, _ = m.Update(formSubmitMsg{name: "api", desc: "d", body: "x"})
	m = updated.(model)
	if !strings.Contains(m.View(), "already exists") {
		t.Fatalf("view missing status: %q", m.View())
	}
}

func TestStaleClearIgnored(t *testing.T) {
	clip := &FakeClipboard{}
	m := newModel(NewBackend(), clip)
	updated, _ := m.Update(copyResultMsg{name: "a", body: "first"})
	m = updated.(model)
	updated, _ = m.Update(copyResultMsg{name: "b", body: "second"})
	m = updated.(model)
	updated, _ = m.Update(clearMsg{seq: m.copySeq - 1}) // stale
	m = updated.(model)
	if clip.Content != "second" {
		t.Fatalf("clipboard=%q", clip.Content)
	}
}

func TestDeleteFlow(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("d"))
	m = updated.(model)
	if m.screen != screenConfirm || m.pendingDelete != "api" {
		t.Fatalf("screen=%v pending=%q", m.screen, m.pendingDelete)
	}
	updated, _ = m.Update(key("n")) // decline
	m = updated.(model)
	if m.screen != screenList || m.pendingDelete != "" {
		t.Fatalf("screen=%v pending=%q", m.screen, m.pendingDelete)
	}
}

func TestDeleteConfirmIssuesRemove(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(entriesMsg{{Name: "api", Desc: "d"}})
	m = updated.(model)
	updated, _ = m.Update(key("d"))
	m = updated.(model)
	_, cmd := m.Update(key("y"))
	if cmd == nil {
		t.Fatal("expected remove cmd")
	}
}
