package tui

import (
	"fmt"

	"charm.land/bubbles/v2/spinner"
	"charm.land/lipgloss/v2"
)

// StepState represents the current state of a step.
type StepState int

const (
	StepPending StepState = iota
	StepRunning
	StepSuccess
	StepFailed
)

// StepModel renders a numbered step with spinner/checkmark/X.
// When Verbose is true, Cmds are shown under the step as a command log.
type StepModel struct {
	Current int
	Total   int
	Label   string
	State   StepState
	Error   string
	Spinner spinner.Model
	Verbose bool
	Cmds    []string // commands executed during this step (populated in verbose mode)
}

// NewStep creates a new step indicator.
func NewStep(current, total int, label string, verbose bool) StepModel {
	s := spinner.New(spinner.WithSpinner(spinner.Dot))
	s.Style = lipgloss.NewStyle().Foreground(ColorCyan)
	return StepModel{
		Current: current,
		Total:   total,
		Label:   label,
		State:   StepPending,
		Spinner: s,
		Verbose: verbose,
	}
}

// View renders the step as a string.
func (m StepModel) View() string {
	prefix := StyleStep.Render(fmt.Sprintf("[%d/%d]", m.Current, m.Total))

	switch m.State {
	case StepRunning:
		line := fmt.Sprintf("%s %s %s", prefix, m.Spinner.View(), m.Label)
		if m.Verbose && len(m.Cmds) > 0 {
			line += "\n    " + StyleDim.Render("↳ "+m.Cmds[len(m.Cmds)-1])
		}
		return line
	case StepSuccess:
		line := fmt.Sprintf("%s %s %s", prefix, StyleSuccess.Render(IconCheck), m.Label)
		if m.Verbose && len(m.Cmds) > 0 {
			for _, c := range m.Cmds {
				line += "\n    " + StyleDim.Render("↳ "+c)
			}
		}
		return line
	case StepFailed:
		line := fmt.Sprintf("%s %s %s", prefix, StyleError.Render(IconCross), m.Label)
		if m.Error != "" {
			line += "\n    " + StyleError.Render(m.Error)
		}
		if m.Verbose && len(m.Cmds) > 0 {
			for _, c := range m.Cmds {
				line += "\n    " + StyleDim.Render("↳ "+c)
			}
		}
		return line
	default:
		return fmt.Sprintf("%s   %s", prefix, StyleDim.Render(m.Label))
	}
}

// AppendCmd adds a command string to the step's log, truncating long lines
// so they stay readable in the TUI.
func (m *StepModel) AppendCmd(cmd string) {
	const maxLen = 80
	if len(cmd) > maxLen {
		cmd = cmd[:maxLen-1] + "…"
	}
	m.Cmds = append(m.Cmds, cmd)
}
