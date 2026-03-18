package phases

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/bubbles/v2/spinner"

	"dreame-root/internal/workspace"
)

// expandCmd executes a tea.Cmd and returns all resulting messages,
// recursively expanding BatchMsg into individual messages.
func expandCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, sub := range batch {
			msgs = append(msgs, expandCmd(tea.Cmd(sub))...)
		}
		return msgs
	}
	return []tea.Msg{msg}
}

// userInputs generates a stream of keypresses to advance through interactive prompts.
// Yields: enter, y, space, enter, y, space, ... repeated.
func userInputs() []tea.Msg {
	return []tea.Msg{
		tea.KeyPressMsg{Code: tea.KeyEnter},
		tea.KeyPressMsg{Code: 'y'},
		tea.KeyPressMsg{Code: ' '},
	}
}

// runPhaseE2E is a generic driver that processes messages and sends user input when stuck.
// It returns when done=true, err!=nil, or maxSteps reached.
func runPhaseE2E(t *testing.T, update func(tea.Msg) (tea.Cmd, bool, error), initCmd tea.Cmd, maxSteps int) int {
	t.Helper()

	var pending []tea.Msg
	pending = append(pending, expandCmd(initCmd)...)

	steps := 0
	stuckCount := 0

	for steps < maxSteps {
		if len(pending) > 0 {
			msg := pending[0]
			pending = pending[1:]
			steps++
			stuckCount = 0

			// Skip spinner ticks
			if _, ok := msg.(spinner.TickMsg); ok {
				continue
			}

			t.Logf("  step %d: %T", steps, msg)
			cmd, done, err := update(msg)
			pending = append(pending, expandCmd(cmd)...)
			if done || err != nil {
				return steps
			}
			continue
		}

		// No pending messages — try user input
		stuckCount++
		if stuckCount > 10 {
			t.Logf("  stuck after %d attempts at step %d", stuckCount, steps)
			return steps
		}

		for _, input := range userInputs() {
			steps++
			cmd, done, err := update(input)
			pending = append(pending, expandCmd(cmd)...)
			if done || err != nil {
				return steps
			}
			if len(pending) > 0 {
				break
			}
		}
	}
	return steps
}

func TestDryRunPrepE2E(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()
	svc := drySvc()
	m := NewPrepModel(ws, svc, false)

	steps := runPhaseE2E(t, func(msg tea.Msg) (tea.Cmd, bool, error) {
		newModel, cmd := m.Update(msg)
		m = newModel.(PrepModel)
		return cmd, m.done, m.Err
	}, m.Init(), 100)

	t.Logf("Prep completed in %d steps", steps)
	if !m.done {
		t.Error("prep not done")
	}
	if m.Err != nil {
		t.Errorf("prep error: %v", m.Err)
	}
	if !contains(m.View().Content, "[DRY RUN]") {
		t.Error("missing [DRY RUN] banner")
	}
}

func TestDryRunReconE2E(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()
	svc := drySvc()

	state, _ := workspace.LoadState(ws.StatePath())
	state.CompletePhase("prep")
	state.Save(ws.StatePath())

	m := NewReconModel(ws, svc, false)

	steps := runPhaseE2E(t, func(msg tea.Msg) (tea.Cmd, bool, error) {
		newModel, cmd := m.Update(msg)
		m = newModel.(ReconModel)
		return cmd, m.done, m.Err
	}, m.Init(), 200)

	t.Logf("Recon completed in %d steps", steps)
	if !m.done {
		t.Error("recon not done")
	}
	if m.Err != nil {
		t.Errorf("recon error: %v", m.Err)
	}
	if !contains(m.View().Content, "[DRY RUN]") {
		t.Error("missing [DRY RUN] banner")
	}
}

func TestDryRunFlashE2E(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()
	svc := drySvc()

	state, _ := workspace.LoadState(ws.StatePath())
	state.CompletePhase("prep")
	state.CompletePhase("recon")
	state.ConfigValue = "dryrun-config-value"
	state.Save(ws.StatePath())

	m := NewFlashModel(ws, svc, false, "")

	steps := runPhaseE2E(t, func(msg tea.Msg) (tea.Cmd, bool, error) {
		newModel, cmd := m.Update(msg)
		m = newModel.(FlashModel)
		return cmd, m.done, m.Err
	}, m.Init(), 50)

	t.Logf("Flash completed in %d steps (state=%d)", steps, m.phaseState)
	if m.Err != nil {
		t.Errorf("flash error: %v", m.Err)
	}
	// Flash uses huh forms for preflight/danger-confirm which can't be driven
	// programmatically without the full TUI runtime. Verify we got past the data
	// steps (unpack, verify, readCheck) and into the preflight state.
	if m.phaseState < flashStatePreflight {
		t.Errorf("expected to reach at least preflight state, got state=%d", m.phaseState)
	}
	if !contains(m.View().Content, "[DRY RUN]") {
		t.Error("missing [DRY RUN] banner")
	}
}

func TestDryRunInstallE2E(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()
	svc := drySvc()

	state, _ := workspace.LoadState(ws.StatePath())
	state.CompletePhase("prep")
	state.CompletePhase("recon")
	state.CompletePhase("flash")
	state.Save(ws.StatePath())

	m := NewInstallModel(ws, svc, false)

	steps := runPhaseE2E(t, func(msg tea.Msg) (tea.Cmd, bool, error) {
		newModel, cmd := m.Update(msg)
		m = newModel.(InstallModel)
		return cmd, m.done, m.Err
	}, m.Init(), 200)

	t.Logf("Install completed in %d steps", steps)
	if m.Err != nil {
		t.Errorf("install error: %v", m.Err)
	}
	if !contains(m.View().Content, "[DRY RUN]") {
		t.Error("missing [DRY RUN] banner")
	}
}
