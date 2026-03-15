package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// PromptMode determines the type of prompt.
type PromptMode int

const (
	// PromptContinue waits for Enter key.
	PromptContinue PromptMode = iota
	// PromptYesNo waits for y/n keypress.
	PromptYesNo
)

// PromptModel handles "Press Enter when ready" and "y/n" prompts.
type PromptModel struct {
	Message string
	Mode    PromptMode
	Done    bool
	Result  bool // for YesNo mode
}

// NewContinuePrompt creates a prompt that waits for Enter.
func NewContinuePrompt(message string) PromptModel {
	return PromptModel{
		Message: message,
		Mode:    PromptContinue,
	}
}

// NewYesNoPrompt creates a prompt that waits for y/n.
func NewYesNoPrompt(message string) PromptModel {
	return PromptModel{
		Message: message,
		Mode:    PromptYesNo,
	}
}

// Update handles key input for the prompt.
func (m PromptModel) Update(msg tea.Msg) (PromptModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch m.Mode {
		case PromptContinue:
			if msg.String() == "enter" {
				m.Done = true
				m.Result = true
				return m, func() tea.Msg { return PromptResultMsg{Confirmed: true} }
			}
		case PromptYesNo:
			switch msg.String() {
			case "y", "Y":
				m.Done = true
				m.Result = true
				return m, func() tea.Msg { return PromptResultMsg{Confirmed: true} }
			case "n", "N":
				m.Done = true
				m.Result = false
				return m, func() tea.Msg { return PromptResultMsg{Confirmed: false} }
			}
		}
	}
	return m, nil
}

// View renders the prompt.
func (m PromptModel) View() string {
	if m.Done {
		if m.Result {
			return StyleSuccess.Render(IconCheck + " " + m.Message)
		}
		return StyleError.Render(IconCross + " " + m.Message)
	}

	switch m.Mode {
	case PromptContinue:
		return fmt.Sprintf("\n%s %s", StyleInfo.Render(IconArrow), m.Message+" (press Enter)")
	case PromptYesNo:
		return fmt.Sprintf("\n%s %s", StyleInfo.Render(IconArrow), m.Message+" (y/n)")
	}
	return ""
}
