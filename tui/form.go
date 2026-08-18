package main

import (
	"regexp"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const bodyTemplate = "# name\n\n## Credentials\n- REAL_ENV_VAR_NAME=value   # use the name the codebase expects, e.g. OPENAI_API_KEY=sk-...\n# paste secrets as-is; for multi-line values (JSON, PEM) note the target\n# env var in Agent instructions — the agent normalizes at use time\n\n## Agent instructions\n\n"

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

type formSubmitMsg struct {
	editing  bool
	origName string // set in edit mode; differs from name when renamed
	name     string
	desc     string
	body     string
}
type formCancelMsg struct{}
type writeResultMsg struct {
	verb string // "added" / "updated" / "removed"
	err  error
}

type formModel struct {
	name     textinput.Model
	desc     textinput.Model
	body     textarea.Model
	focus    int // 0=name, 1=desc, 2=body
	editing  bool
	origName string // edit mode: the entry's current name (rename detection)
	err      string
}

func newForm() formModel {
	name := textinput.New()
	name.Placeholder = "entry-name"
	name.Focus()
	desc := textinput.New()
	desc.Placeholder = "env: purpose (ENV_VAR_NAME)"
	body := textarea.New()
	body.SetValue(bodyTemplate)
	body.SetHeight(10)
	return formModel{name: name, desc: desc, body: body}
}

func newAddForm() formModel { return newForm() }

func newEditForm(name, desc, body string) formModel {
	f := newForm()
	f.editing = true
	f.origName = name
	f.name.SetValue(name)
	f.desc.SetValue(desc)
	f.body.SetValue(body)
	f.focus = 1
	f.name.Blur()
	f.desc.Focus()
	return f
}

func (f formModel) validate() string {
	if !nameRe.MatchString(f.name.Value()) {
		return "invalid name — lowercase letters, digits, dashes"
	}
	if f.desc.Value() == "" {
		return "description required"
	}
	if f.body.Value() == "" || f.body.Value() == bodyTemplate {
		return "body required — fill in credentials and instructions"
	}
	return ""
}

func (f *formModel) focusCurrent() {
	f.name.Blur()
	f.desc.Blur()
	f.body.Blur()
	switch f.focus {
	case 0:
		f.name.Focus()
	case 1:
		f.desc.Focus()
	case 2:
		f.body.Focus()
	}
}

func (f formModel) Update(msg tea.Msg) (formModel, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}
	switch key.String() {
	case "esc":
		return f, func() tea.Msg { return formCancelMsg{} }
	case "ctrl+s":
		if errText := f.validate(); errText != "" {
			f.err = errText
			return f, nil
		}
		submit := formSubmitMsg{
			editing:  f.editing,
			origName: f.origName,
			name:     f.name.Value(),
			desc:     f.desc.Value(),
			body:     f.body.Value(),
		}
		return f, func() tea.Msg { return submit }
	case "tab", "shift+tab":
		if key.String() == "tab" {
			f.focus++
			if f.focus > 2 {
				f.focus = 0
			}
		} else {
			f.focus--
			if f.focus < 0 {
				f.focus = 2
			}
		}
		f.focusCurrent()
		return f, nil
	}
	f.err = ""
	var cmd tea.Cmd
	switch f.focus {
	case 0:
		f.name, cmd = f.name.Update(msg)
	case 1:
		f.desc, cmd = f.desc.Update(msg)
	case 2:
		f.body, cmd = f.body.Update(msg)
	}
	return f, cmd
}

func (f formModel) View() string {
	title := "Add entry"
	if f.editing {
		title = "Edit entry"
	}
	s := title + "\n\nname:  " + f.name.View() + "\ndesc:  " + f.desc.View() +
		"\n\n" + f.body.View() + "\n"
	if f.err != "" {
		s += "\n" + f.err + "\n"
	}
	s += "\n(ctrl+s save · esc cancel · tab next field)"
	return s
}
