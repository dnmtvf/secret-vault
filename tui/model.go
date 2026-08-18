package main

import (
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenList screen = iota
	screenForm
	screenConfirm
)

var statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

type item struct{ Entry }

func (i item) Title() string       { return i.Name }
func (i item) Description() string { return i.Desc }
func (i item) FilterValue() string { return i.Name + " " + i.Desc }

// Messages.
type entriesMsg []Entry
type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

func loadEntries(b *Backend) tea.Cmd {
	return func() tea.Msg {
		entries, err := b.List()
		if err != nil {
			return errMsg{err}
		}
		return entriesMsg(entries)
	}
}

// Messages for the copy flow.
type copyResultMsg struct {
	name string
	body string
	err  error
}
type clearMsg struct{ seq int }

type editEntryMsg struct {
	entry Entry
	body  string
}

func copySecret(b *Backend, name string, seq int) tea.Cmd {
	return func() tea.Msg {
		body, err := b.Get(name)
		return copyResultMsg{name: name, body: body, err: err}
	}
}

func autoClear(seq int) tea.Cmd {
	return tea.Tick(clearAfter, func(time.Time) tea.Msg { return clearMsg{seq} })
}

type model struct {
	backend       *Backend
	clip          Clipboard
	list          list.Model
	form          formModel
	screen        screen
	status        string
	pendingDelete string
	copySeq       int
	width         int
	height        int
}

func newModel(b *Backend, c Clipboard) model {
	l := list.New(nil, list.NewDefaultDelegate(), 80, 20)
	l.Title = "vault"
	l.SetShowHelp(true)
	return model{
		backend: b,
		clip:    c,
		list:    l,
		screen:  screenList,
		status:  "enter: copy · a: add · e: edit · d: delete · /: filter · q: quit",
	}
}

func (m model) Init() tea.Cmd { return loadEntries(m.backend) }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width, msg.Height-2)
		return m, nil
	case entriesMsg:
		items := make([]list.Item, len(msg))
		for i, e := range msg {
			items[i] = item{e}
		}
		m.list.SetItems(items)
		return m, nil
	case errMsg:
		m.status = msg.err.Error()
		return m, nil
	case copyResultMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		if err := m.clip.Set(msg.body); err != nil {
			m.status = "clipboard error: " + err.Error()
			return m, nil
		}
		m.copySeq++ // only after a successful Set, so a failure keeps the previous tick live
		m.status = "copied '" + msg.name + "' — clears in 45s"
		return m, autoClear(m.copySeq)
	case clearMsg:
		if msg.seq == m.copySeq && m.copySeq > 0 {
			m.clip.Set("")
			m.status = "clipboard cleared"
		}
		return m, nil
	case editEntryMsg:
		m.form = newEditForm(msg.entry.Name, msg.entry.Desc, msg.body)
		m.screen = screenForm
		return m, nil
	case formCancelMsg:
		m.screen = screenList
		return m, nil
	case formSubmitMsg:
		if !msg.editing {
			for _, li := range m.list.Items() {
				if li.(item).Name == msg.name {
					m.status = "entry '" + msg.name + "' already exists"
					return m, nil // stay on form
				}
			}
		}
		verb := "added"
		if msg.editing {
			verb = "updated"
			if msg.name != msg.origName {
				verb = "renamed '" + msg.origName + "' to '" + msg.name + "'"
			}
		}
		m.status = "saving '" + msg.name + "'…"
		return m, func() tea.Msg {
			var err error
			if msg.editing {
				if msg.name != msg.origName {
					if err = m.backend.Rename(msg.origName, msg.name); err != nil {
						return writeResultMsg{verb: verb, err: err}
					}
				}
				err = m.backend.Edit(msg.name, msg.desc, msg.body)
			} else {
				err = m.backend.Add(msg.name, msg.desc, msg.body)
			}
			return writeResultMsg{verb: verb, err: err}
		}
	case writeResultMsg:
		if msg.err != nil {
			if m.screen == screenConfirm {
				m.screen = screenList
			}
			m.status = msg.err.Error()
			return m, nil
		}
		m.screen = screenList
		m.status = msg.verb
		return m, loadEntries(m.backend)
	case tea.KeyMsg:
		if m.screen == screenConfirm {
			switch msg.String() {
			case "y":
				name := m.pendingDelete
				m.pendingDelete = ""
				m.status = "removing '" + name + "'…"
				return m, func() tea.Msg {
					return writeResultMsg{verb: "removed '" + name + "'", err: m.backend.Remove(name)}
				}
			default: // n, esc, anything else
				m.pendingDelete = ""
				m.screen = screenList
				return m, nil
			}
		}
		if m.screen == screenForm {
			var cmd tea.Cmd
			m.form, cmd = m.form.Update(msg)
			return m, cmd
		}
		if m.screen == screenList && m.list.FilterState() != list.Filtering {
			switch msg.String() {
			case "ctrl+c", "q":
				if m.copySeq > 0 {
					m.clip.Set("")
				}
				return m, tea.Quit
			case "enter":
				if it, ok := m.list.SelectedItem().(item); ok {
					m.status = "Touch ID required for '" + it.Name + "'…"
					return m, copySecret(m.backend, it.Name, m.copySeq+1)
				}
			case "a":
				m.form = newAddForm()
				m.screen = screenForm
				return m, nil
			case "e":
				if it, ok := m.list.SelectedItem().(item); ok {
					m.status = "Touch ID required for '" + it.Name + "'…"
					return m, func() tea.Msg {
						body, err := m.backend.Get(it.Name)
						if err != nil {
							return errMsg{err}
						}
						return editEntryMsg{entry: it.Entry, body: body}
					}
				}
			case "d":
				if it, ok := m.list.SelectedItem().(item); ok {
					m.pendingDelete = it.Name
					m.screen = screenConfirm
					return m, nil
				}
			}
		}
	}
	if m.screen == screenList {
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) View() string {
	switch m.screen {
	case screenConfirm:
		return "Delete '" + m.pendingDelete + "'? [y/N]\n"
	case screenForm:
		v := m.form.View()
		if m.status != "" {
			v += "\n" + statusStyle.Render(m.status)
		}
		return v
	}
	return m.list.View() + "\n" + statusStyle.Render(m.status)
}
