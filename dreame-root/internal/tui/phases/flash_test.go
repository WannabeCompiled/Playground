package phases

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"dreame-root/internal/exec"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

func TestFlashModel_Init(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	cmd := model.Init()
	if cmd == nil {
		t.Fatal("Init returned nil cmd")
	}
}

func TestFlashModel_ConfigMismatchAborts(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	// Set up state with a specific config value
	state := &workspace.State{}
	state.ConfigValue = "expected-config-123"
	state.Save(ws.StatePath())

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")
	model.state = state

	// Simulate a FlashStepMsg with a config mismatch error
	mismatchErr := tui.FlashStepMsg{
		Command: "fastboot getvar config",
		Err:     &testError{msg: "CONFIG VALUE MISMATCH"},
	}

	newModel, _ := model.Update(mismatchErr)
	flash := newModel.(FlashModel)

	if flash.flashErr == nil {
		t.Error("expected flash error to be set on config mismatch")
	}
	if flash.steps[flashStepFlashSequence-1].State != tui.StepFailed {
		t.Error("expected flash sequence step to be failed")
	}
}

func TestFlashModel_PreflightFailureAborts(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")
	model.phaseState = flashStatePreflight

	newModel, cmd := model.Update(tui.PreflightResultMsg{
		Passed: false,
		Failed: "Robot has insufficient battery",
	})

	flash := newModel.(FlashModel)
	if flash.Err == nil {
		t.Error("expected error on preflight failure")
	}
	if !flash.done {
		t.Error("expected done on preflight failure")
	}
	if cmd == nil {
		t.Error("expected quit command")
	}
}

func TestFlashModel_DangerConfirmRejection(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")
	model.phaseState = flashStateDangerConfirm

	newModel, _ := model.Update(tui.PromptResultMsg{Confirmed: false})
	flash := newModel.(FlashModel)

	if flash.Err == nil {
		t.Error("expected error on danger confirm rejection")
	}
	if flash.steps[flashStepConfirm-1].State != tui.StepFailed {
		t.Error("expected confirm step to be failed")
	}
}

func TestFlashModel_CtrlCBlockedDuringFlash(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")
	model.phaseState = flashStateFlashing

	newModel, cmd := model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	flash := newModel.(FlashModel)

	if flash.ctrlcWarn != true {
		t.Error("expected ctrlcWarn to be set during flashing")
	}
	if cmd != nil {
		t.Error("expected no command (should NOT quit during flash)")
	}
}

func TestFlashModel_FELRetryFlow(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	// FEL verification fails
	newModel, _ := model.Update(flashFELFailedMsg{err: &testError{msg: "FEL not found"}})
	flash := newModel.(FlashModel)

	if flash.phaseState != flashStateRetryFEL {
		t.Errorf("expected retry FEL state, got %d", flash.phaseState)
	}
	if flash.felError == "" {
		t.Error("expected felError to be set")
	}

	// User says yes to retry
	newModel, cmd := flash.Update(tui.PromptResultMsg{Confirmed: true})
	flash = newModel.(FlashModel)

	if flash.phaseState != flashStateRunning {
		t.Error("expected running state after retry confirmation")
	}
	if cmd == nil {
		t.Error("expected command to run FEL verification")
	}
}

func TestFlashModel_FELRetryAbort(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	// FEL verification fails
	newModel, _ := model.Update(flashFELFailedMsg{err: &testError{msg: "FEL not found"}})
	flash := newModel.(FlashModel)

	// User says no to retry
	newModel, _ = flash.Update(tui.PromptResultMsg{Confirmed: false})
	flash = newModel.(FlashModel)

	if flash.Err == nil {
		t.Error("expected error on FEL retry abort")
	}
	if !flash.done {
		t.Error("expected done on FEL retry abort")
	}
}

func TestFlashModel_FlashSubStepProgression(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	// Set up flash commands
	model.flashCmds = []flashCmd{
		{Label: "step 1", Args: []string{"getvar", "config"}},
		{Label: "step 2", Args: []string{"oem", "dust", "check"}},
		{Label: "step 3", Args: []string{"oem", "prep"}},
	}
	model.flashDone = make([]bool, 3)
	model.flashStep = 0
	model.phaseState = flashStateFlashing

	// First sub-step completes
	newModel, cmd := model.Update(tui.FlashStepMsg{Command: "step 1", Success: true})
	flash := newModel.(FlashModel)
	if flash.flashStep != 1 {
		t.Errorf("expected flashStep 1, got %d", flash.flashStep)
	}
	if !flash.flashDone[0] {
		t.Error("expected first flash done to be true")
	}
	if cmd == nil {
		t.Error("expected next sub-step command")
	}
}

func TestFlashModel_DryRunBanner(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	view := model.View()
	if !contains(view.Content, "[DRY RUN]") {
		t.Error("expected [DRY RUN] in flash banner")
	}
}

func TestFlashModel_DryRunSkipsSignalBlocking(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	// Create needed dustbuilder files for the flash sequence to reference
	os.MkdirAll(ws.DustbuilderDir(), 0o755)

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")
	model.state = &workspace.State{ConfigValue: "dryrun-config-value"}
	model.checkValue = "test-check"

	// Begin flash sequence
	model.beginFlashSequence()

	// In dry-run, sigBlocked should NOT be set
	if model.sigBlocked != nil {
		t.Error("expected sigBlocked to be nil in dry-run mode")
	}
}

func TestFlashModel_VerifyFiles_DryRunSkipsSizeCheck(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	// Create tiny files (would fail real size check)
	for _, f := range expectedFlashFiles {
		p := filepath.Join(ws.DustbuilderDir(), f)
		os.WriteFile(p, []byte("tiny"), 0o644)
	}

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	// Run the verify files step closure directly
	stepCmd := model.runStep(flashStepVerifyFiles)
	msg := stepCmd().(tui.StepCompleteMsg)

	if msg.Err != nil {
		t.Errorf("expected no error in dry-run file verification, got: %v", msg.Err)
	}
}

func TestFlashModel_RunFlashSubStep_WithPlayback(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()
	os.MkdirAll(ws.DustbuilderDir(), 0o755)

	// Use playback runner with expected responses
	runner := exec.NewPlaybackRunnerFromEntries([]exec.RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"getvar", "config"},
			Stderr:   "config: test-config-value\nFinished.",
			ExitCode: 0,
		},
	})

	svc := &drySvcType{runner: runner}
	model := NewFlashModel(ws, svc.build(), false, "/tmp/test.zip")
	model.state = &workspace.State{ConfigValue: "test-config-value"}
	model.flashCmds = []flashCmd{
		{Label: "fastboot getvar config", Args: []string{"getvar", "config"}},
	}
	model.flashDone = make([]bool, 1)
	model.flashStep = 0

	// Run the flash sub-step
	cmd := model.runFlashSubStep()
	msg := cmd().(tui.FlashStepMsg)

	if msg.Err != nil {
		t.Errorf("expected no error, got: %v", msg.Err)
	}
	if !msg.Success {
		t.Error("expected success")
	}
}

func TestFlashModel_Toc1CompletedTracking(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	// Set up flash commands (same as real flash sequence)
	model.flashCmds = []flashCmd{
		{Label: "fastboot getvar config", Args: []string{"getvar", "config"}},
		{Label: "fastboot oem dust abc", Args: []string{"oem", "dust", "abc"}},
		{Label: "fastboot oem prep", Args: []string{"oem", "prep"}},
		{Label: "fastboot flash toc1 toc1.img", Args: []string{"flash", "toc1", "toc1.img"}},
		{Label: "fastboot flash boot1 boot.img", Args: []string{"flash", "boot1", "boot.img"}},
	}
	model.flashDone = make([]bool, 5)
	model.flashStep = 0
	model.phaseState = flashStateFlashing

	// Step through getvar, dust, prep — toc1 should NOT be completed yet
	for i := 0; i < 3; i++ {
		newModel, _ := model.Update(tui.FlashStepMsg{Command: model.flashCmds[model.flashStep].Label, Success: true})
		model = newModel.(FlashModel)
	}
	if model.toc1Completed {
		t.Error("toc1Completed should be false before toc1 step")
	}

	// Complete toc1 step
	newModel, _ := model.Update(tui.FlashStepMsg{Command: "fastboot flash toc1 toc1.img", Success: true})
	model = newModel.(FlashModel)
	if !model.toc1Completed {
		t.Error("toc1Completed should be true after toc1 step succeeds")
	}
}

func TestFlashModel_PostToc1FailureShowsRecoveryCommands(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	model.flashCmds = []flashCmd{
		{Label: "fastboot flash toc1 toc1.img", Args: []string{"flash", "toc1", "toc1.img"}},
		{Label: "fastboot flash boot1 boot.img", Args: []string{"flash", "boot1", "boot.img"}},
		{Label: "fastboot flash rootfs1 rootfs.img", Args: []string{"flash", "rootfs1", "rootfs.img"}},
	}
	model.flashDone = make([]bool, 3)
	model.flashStep = 0
	model.phaseState = flashStateFlashing
	model.toc1Completed = true
	model.flashStep = 1 // toc1 done, now on boot1

	// boot1 fails
	newModel, _ := model.Update(tui.FlashStepMsg{
		Command: "fastboot flash boot1 boot.img",
		Err:     &testError{msg: "device disconnected"},
	})
	flash := newModel.(FlashModel)

	view := flash.View()
	// Should NOT advise powering off as a recovery action
	// (the message says "Do NOT power off" which is correct — we check for the BAD advice pattern)
	if contains(view.Content, "safe to power off") || contains(view.Content, "Power off the robot (hold") {
		t.Error("post-toc1 failure should NOT advise powering off the robot as a recovery action")
	}
	// Should show remaining commands
	if !contains(view.Content, "DO NOT POWER OFF") {
		t.Error("post-toc1 failure should show DO NOT POWER OFF warning")
	}
	if !contains(view.Content, "rootfs1") {
		t.Error("post-toc1 failure should show remaining flash commands including rootfs1")
	}
}

func TestFlashModel_PreToc1FailureIsSafe(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewFlashModel(ws, svc, false, "/tmp/test.zip")

	model.flashCmds = []flashCmd{
		{Label: "fastboot oem dust abc", Args: []string{"oem", "dust", "abc"}},
		{Label: "fastboot oem prep", Args: []string{"oem", "prep"}},
	}
	model.flashDone = make([]bool, 2)
	model.flashStep = 0
	model.phaseState = flashStateFlashing

	// dust command fails
	newModel, _ := model.Update(tui.FlashStepMsg{
		Command: "fastboot oem dust abc",
		Err:     &testError{msg: "FAILED (remote: invalid check value)"},
	})
	flash := newModel.(FlashModel)

	view := flash.View()
	// Pre-toc1 failure SHOULD mention safe to power off
	if !contains(view.Content, "safe to power off") {
		t.Error("pre-toc1 failure should say it's safe to power off")
	}
}

func TestValidateCheckValue(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"valid hex 32 chars", "836064ae31f4806c844f708ab8398367", false},
		{"valid hex 64 chars", "836064ae31f4806c844f708ab8398367836064ae31f4806c844f708ab8398367", false},
		{"empty", "", true},
		{"too short", "abc", true},
		{"non-hex character", "836064ae31f4806c844f708ab839836g", true},
		{"spaces", "836064ae 31f4806c", true},
		{"newline", "836064ae\n31f4806c844f708ab8398367", true},
		{"HTML content", "<html>not a check value</html>", true},
		{"uppercase hex", "836064AE31F4806C844F708AB8398367", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateCheckValue(tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateCheckValue(%q) error = %v, wantErr %v", tt.value, err, tt.wantErr)
			}
		})
	}
}

// drySvcType helps construct Services with custom runners for tests.
type drySvcType struct {
	runner exec.CmdRunner
}

func (d *drySvcType) build() *services.Services {
	return &services.Services{
		Runner:  d.runner,
		Checker: tui.DrySystemChecker{},
		DryRun:  true,
	}
}
