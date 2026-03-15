package tui

import (
	"fmt"

	"charm.land/bubbles/v2/progress"
	"charm.land/lipgloss/v2"
)

// ProgressModel wraps a bubbles progress bar for downloads.
type ProgressModel struct {
	ID       string
	Label    string
	bar      progress.Model
	percent  float64
	complete bool
}

// NewProgress creates a progress bar.
func NewProgress(id, label string) ProgressModel {
	bar := progress.New(
		progress.WithDefaultBlend(),
	)
	bar.SetWidth(40)
	return ProgressModel{
		ID:    id,
		Label: label,
		bar:   bar,
	}
}

// SetPercent updates the progress percentage (0.0 to 1.0).
func (m *ProgressModel) SetPercent(p float64) {
	m.percent = p
	if p >= 1.0 {
		m.complete = true
	}
}

// View renders the progress bar.
func (m ProgressModel) View() string {
	if m.complete {
		return fmt.Sprintf("  %s %s %s",
			lipgloss.NewStyle().Foreground(ColorGreen).Render(IconCheck),
			m.Label,
			StyleDim.Render("done"))
	}
	return fmt.Sprintf("  %s  %s", m.Label, m.bar.ViewAs(m.percent))
}
