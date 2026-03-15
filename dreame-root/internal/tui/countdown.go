package tui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
)

// CountdownModel displays an elapsed timer for the flash watchdog.
// Uses tea.Tick instead of goroutines. Computes elapsed from startTime
// to avoid drift accumulation.
type CountdownModel struct {
	Limit     time.Duration
	startTime time.Time
	elapsed   time.Duration
	Active    bool
}

// NewCountdown creates a countdown with the given limit.
func NewCountdown(limit time.Duration) CountdownModel {
	return CountdownModel{Limit: limit}
}

// Start begins the countdown.
func (m *CountdownModel) Start() tea.Cmd {
	m.startTime = time.Now()
	m.Active = true
	return m.tick()
}

func (m CountdownModel) tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return CountdownTickMsg{
			Elapsed: time.Since(m.startTime),
			Limit:   m.Limit,
		}
	})
}

// Update processes tick messages.
func (m CountdownModel) Update(msg tea.Msg) (CountdownModel, tea.Cmd) {
	switch msg := msg.(type) {
	case CountdownTickMsg:
		if !m.Active {
			return m, nil
		}
		m.elapsed = msg.Elapsed
		return m, m.tick()
	}
	return m, nil
}

// Stop halts the countdown.
func (m *CountdownModel) Stop() {
	m.Active = false
}

// View renders the countdown timer.
func (m CountdownModel) View() string {
	if !m.Active {
		return ""
	}

	secs := int(m.elapsed.Seconds())
	limitSecs := int(m.Limit.Seconds())

	text := fmt.Sprintf("⏱ Elapsed: %ds / %ds", secs, limitSecs)

	switch {
	case secs >= 150:
		return StyleTimerCrit.Render(text)
	case secs >= 120:
		return StyleTimerWarn.Render(text)
	default:
		return StyleTimerNormal.Render(text)
	}
}
