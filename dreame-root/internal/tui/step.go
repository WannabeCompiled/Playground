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
type StepModel struct {
	Current int
	Total   int
	Label   string
	State   StepState
	Error   string
	Spinner spinner.Model
}

// NewStep creates a new step indicator.
func NewStep(current, total int, label string) StepModel {
	s := spinner.New(spinner.WithSpinner(spinner.Dot))
	s.Style = lipgloss.NewStyle().Foreground(ColorCyan)
	return StepModel{
		Current: current,
		Total:   total,
		Label:   label,
		State:   StepPending,
		Spinner: s,
	}
}

// View renders the step as a string.
func (m StepModel) View() string {
	prefix := StyleStep.Render(fmt.Sprintf("[%d/%d]", m.Current, m.Total))

	switch m.State {
	case StepRunning:
		return fmt.Sprintf("%s %s %s", prefix, m.Spinner.View(), m.Label)
	case StepSuccess:
		return fmt.Sprintf("%s %s %s", prefix, StyleSuccess.Render(IconCheck), m.Label)
	case StepFailed:
		line := fmt.Sprintf("%s %s %s", prefix, StyleError.Render(IconCross), m.Label)
		if m.Error != "" {
			line += "\n    " + StyleError.Render(m.Error)
		}
		return line
	default:
		return fmt.Sprintf("%s   %s", prefix, StyleDim.Render(m.Label))
	}
}
