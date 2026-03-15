package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// PreflightModel runs an interactive checklist using Huh confirm fields.
type PreflightModel struct {
	form   *huh.Form
	items  []string
	values []bool
	Done   bool
	Passed bool
	Failed string
}

// NewPreflight creates a preflight checklist with the given items.
func NewPreflight(items []string) PreflightModel {
	values := make([]bool, len(items))
	fields := make([]huh.Field, len(items))
	for i, item := range items {
		fields[i] = huh.NewConfirm().
			Title(item).
			Value(&values[i])
	}

	form := huh.NewForm(huh.NewGroup(fields...))

	return PreflightModel{
		form:   form,
		items:  items,
		values: values,
	}
}

// Init initializes the form.
func (m PreflightModel) Init() tea.Cmd {
	return m.form.Init()
}

// Update delegates to the form.
func (m PreflightModel) Update(msg tea.Msg) (PreflightModel, tea.Cmd) {
	model, cmd := m.form.Update(msg)
	if f, ok := model.(*huh.Form); ok {
		m.form = f
	}

	if m.form.State == huh.StateCompleted {
		m.Done = true
		// Check all values are true
		m.Passed = true
		for i, v := range m.values {
			if !v {
				m.Passed = false
				m.Failed = m.items[i]
				break
			}
		}
		return m, func() tea.Msg {
			return PreflightResultMsg{Passed: m.Passed, Failed: m.Failed}
		}
	}

	if m.form.State == huh.StateAborted {
		m.Done = true
		m.Passed = false
		m.Failed = "aborted by user"
		return m, func() tea.Msg {
			return PreflightResultMsg{Passed: false, Failed: "aborted by user"}
		}
	}

	return m, cmd
}

// View renders the form.
func (m PreflightModel) View() string {
	header := StyleBold.Render("PRE-FLIGHT CHECKLIST") + "\n\n"
	return header + m.form.View()
}
