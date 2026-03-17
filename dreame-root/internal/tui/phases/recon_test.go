package phases

import (
	"testing"

	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

func TestReconModel_Init(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	cmd := model.Init()
	if cmd == nil {
		t.Fatal("Init returned nil cmd")
	}
}

func TestReconModel_LoadStateRequiresPrep(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	// State exists but prep is not complete
	state := &workspace.State{}
	state.Save(ws.StatePath())

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	// Run load state step directly
	cmd := model.runStep(reconStepLoadState)
	msg := cmd().(tui.StepCompleteMsg)

	if msg.Err == nil {
		t.Error("expected error when prep phase not complete")
	}
}

func TestReconModel_LoadStateSuccess(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	// Create state with prep completed
	state := &workspace.State{}
	state.CompletePhase("prep")
	state.Save(ws.StatePath())

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	// Run load state step
	cmd := model.runStep(reconStepLoadState)
	msg := cmd().(tui.StepCompleteMsg)

	if msg.Err != nil {
		t.Errorf("unexpected error: %v", msg.Err)
	}
	if msg.Result == nil {
		t.Error("expected state result")
	}
}

func TestReconModel_FELFailureTriggerRetry(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	// FEL verification fails
	newModel, _ := model.Update(reconFELFailedMsg{err: &testError{msg: "FEL not found"}})
	recon := newModel.(ReconModel)

	if recon.phaseState != reconStateRetryFEL {
		t.Errorf("expected retry FEL state, got %d", recon.phaseState)
	}
}

func TestReconModel_FELRetryConfirm(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)
	model.phaseState = reconStateRetryFEL

	newModel, cmd := model.Update(tui.PromptResultMsg{Confirmed: true})
	recon := newModel.(ReconModel)

	if recon.phaseState != reconStateRunning {
		t.Error("expected running state after FEL retry confirm")
	}
	if cmd == nil {
		t.Error("expected command to re-run FEL verification")
	}
}

func TestReconModel_FELRetryAbort(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)
	model.phaseState = reconStateRetryFEL

	newModel, _ := model.Update(tui.PromptResultMsg{Confirmed: false})
	recon := newModel.(ReconModel)

	if recon.Err == nil {
		t.Error("expected error on FEL retry abort")
	}
	if !recon.done {
		t.Error("expected done on FEL retry abort")
	}
}

func TestReconModel_NextStepsShowsConfigValue(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	// Simulate next steps message
	newModel, _ := model.Update(reconNextStepsMsg{configVal: "ABC123"})
	recon := newModel.(ReconModel)

	if recon.phaseState != reconStateShowNextSteps {
		t.Error("expected show next steps state")
	}
	if !contains(recon.nextSteps, "ABC123") {
		t.Error("expected config value in next steps text")
	}
}

func TestReconModel_ConfigValueCaptured(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	newModel, _ := model.Update(tui.StepCompleteMsg{
		StepID: reconStepConfigValue,
		Result: "MY-CONFIG-VALUE",
	})
	recon := newModel.(ReconModel)

	if recon.configValue != "MY-CONFIG-VALUE" {
		t.Errorf("expected config value to be captured, got: %q", recon.configValue)
	}
}

func TestReconModel_DryRunBanner(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewReconModel(ws, svc, false)

	view := model.View()
	if !contains(view.Content, "[DRY RUN]") {
		t.Error("expected [DRY RUN] in recon banner")
	}
}
