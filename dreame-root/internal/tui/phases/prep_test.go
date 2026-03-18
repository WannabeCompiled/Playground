package phases

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"dreame-root/internal/download"
	"dreame-root/internal/exec"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

// drySvc creates a dry-run Services for testing.
func drySvc() *services.Services {
	return &services.Services{
		Runner:     exec.NewDryRunner(nil),
		Downloader: download.NewDryDownloader(nil),
		Checker:    tui.DrySystemChecker{},
		DryRun:     true,
	}
}

func TestPrepModel_StepProgression(t *testing.T) {
	ws := workspace.New(t.TempDir())
	if err := ws.Init(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	// Init should return batch of spinner tick + first step
	cmd := model.Init()
	if cmd == nil {
		t.Fatal("Init returned nil cmd")
	}
}

func TestPrepModel_SafetyStep(t *testing.T) {
	ws := workspace.New(t.TempDir())
	if err := ws.Init(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	// Simulate safety check completing
	newModel, cmd := model.Update(tui.StepCompleteMsg{
		StepID: prepStepSafety,
		Result: prepSafetyResult{vmWarn: "", fsWarn: ""},
	})

	prep := newModel.(PrepModel)
	if prep.steps[prepStepSafety-1].State != tui.StepSuccess {
		t.Errorf("expected safety step to be success, got %v", prep.steps[prepStepSafety-1].State)
	}
	if cmd == nil {
		t.Error("expected next step cmd, got nil")
	}
}

func TestPrepModel_SafetyWithWarnings(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	newModel, _ := model.Update(tui.StepCompleteMsg{
		StepID: prepStepSafety,
		Result: prepSafetyResult{vmWarn: "VM detected", fsWarn: "tmpfs warning"},
	})

	prep := newModel.(PrepModel)
	if prep.vmWarning != "VM detected" {
		t.Errorf("expected VM warning, got: %q", prep.vmWarning)
	}
	if prep.fsWarning != "tmpfs warning" {
		t.Errorf("expected tmpfs warning, got: %q", prep.fsWarning)
	}
}

func TestPrepModel_StepError(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	errMsg := tui.StepCompleteMsg{
		StepID: prepStepPackages,
		Err:    errorf("apt-get install failed"),
	}

	newModel, cmd := model.Update(errMsg)
	prep := newModel.(PrepModel)

	if prep.Err == nil {
		t.Error("expected error to be set")
	}
	if prep.steps[prepStepPackages-1].State != tui.StepFailed {
		t.Error("expected step to be failed")
	}
	if !prep.done {
		t.Error("expected done to be true")
	}
	// Should return tea.Quit
	if cmd == nil {
		t.Error("expected quit command")
	}
}

func TestPrepModel_CtrlCQuits(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	_, cmd := model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Error("expected quit command on ctrl+c")
	}
}

func TestPrepModel_DryRunBanner(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	view := model.View()
	if !contains(view.Content, "[DRY RUN]") {
		t.Error("expected [DRY RUN] in banner when dry-run is active")
	}
}

func TestPrepModel_NoDryRunBanner(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := &services.Services{
		Runner:     exec.NewDryRunner(nil),
		Downloader: download.NewDryDownloader(nil),
		Checker:    tui.DrySystemChecker{},
		DryRun:     false,
	}
	model := NewPrepModel(ws, svc, false)

	view := model.View()
	if contains(view.Content, "[DRY RUN]") {
		t.Error("should not show [DRY RUN] when dry-run is false")
	}
}

func TestPrepModel_FullSequence(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	// Walk through all 9 steps
	for step := 1; step <= totalPrepSteps; step++ {
		var result any
		switch step {
		case prepStepSafety:
			result = prepSafetyResult{}
		case prepStepVerifyTools:
			state := &workspace.State{}
			state.ToolVersions.SunxiFel = "test-version"
			state.ToolVersions.Fastboot = "test-version"
			result = state
		}

		msg := tui.StepCompleteMsg{StepID: step, Result: result}
		newModel, _ := model.Update(msg)
		model = newModel.(PrepModel)
	}

	if !model.done {
		t.Error("expected model to be done after all steps")
	}
	if model.Err != nil {
		t.Errorf("expected no error, got: %v", model.Err)
	}
	// dry-run: should wait for a keypress rather than quitting immediately
	if !model.waitingForKey {
		t.Error("expected waitingForKey=true in dry-run after all steps")
	}
	if !contains(model.View().Content, "Press any key to exit") {
		t.Error("expected 'Press any key to exit' prompt in dry-run view")
	}
}

func TestPrepModel_DryRunKeyPressExits(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewPrepModel(ws, svc, false)

	// Drive through all steps to reach waitingForKey state
	for step := 1; step <= totalPrepSteps; step++ {
		var result any
		if step == prepStepSafety {
			result = prepSafetyResult{}
		}
		newModel, _ := model.Update(tui.StepCompleteMsg{StepID: step, Result: result})
		model = newModel.(PrepModel)
	}
	if !model.waitingForKey {
		t.Fatal("expected waitingForKey=true")
	}

	// Any non-quit key should now produce tea.Quit
	_, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Error("expected tea.Quit cmd after keypress when waitingForKey")
	}
}

// helpers

func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && containsString(s, substr)
}

func containsString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

type testError struct {
	msg string
}

func (e *testError) Error() string { return e.msg }

func errorf(format string, args ...any) error {
	if len(args) == 0 {
		return &testError{msg: format}
	}
	return &testError{msg: format}
}
