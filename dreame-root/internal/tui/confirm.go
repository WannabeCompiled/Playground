package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// DangerConfirmModel requires the user to type an exact word to proceed.
type DangerConfirmModel struct {
	Prompt       string
	RequiredWord string
	form         *huh.Form
	value        string
	Done         bool
	Confirmed    bool
}

// NewDangerConfirm creates a danger confirmation prompt.
func NewDangerConfirm(prompt, requiredWord string) DangerConfirmModel {
	var value string
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title(fmt.Sprintf("Type \"%s\" to proceed", requiredWord)).
				Placeholder(requiredWord).
				Value(&value).
				Validate(func(s string) error {
					if s != requiredWord {
						return fmt.Errorf("type \"%s\" exactly", requiredWord)
					}
					return nil
				}),
		),
	)

	return DangerConfirmModel{
		Prompt:       prompt,
		RequiredWord: requiredWord,
		form:         form,
		value:        value,
	}
}

// Init initializes the form.
func (m DangerConfirmModel) Init() tea.Cmd {
	return m.form.Init()
}

// Update delegates to the form.
func (m DangerConfirmModel) Update(msg tea.Msg) (DangerConfirmModel, tea.Cmd) {
	model, cmd := m.form.Update(msg)
	if f, ok := model.(*huh.Form); ok {
		m.form = f
	}

	if m.form.State == huh.StateCompleted {
		m.Done = true
		m.Confirmed = true
		return m, func() tea.Msg {
			return PromptResultMsg{Confirmed: true}
		}
	}

	if m.form.State == huh.StateAborted {
		m.Done = true
		m.Confirmed = false
		return m, func() tea.Msg {
			return PromptResultMsg{Confirmed: false}
		}
	}

	return m, cmd
}

// View renders the danger confirmation.
func (m DangerConfirmModel) View() string {
	box := StyleDangerBox.Render(m.Prompt)
	return box + "\n\n" + m.form.View()
}
