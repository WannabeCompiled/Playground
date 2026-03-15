package phases

import (
	"testing"

	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

func TestInstallModel_Init(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	cmd := model.Init()
	if cmd == nil {
		t.Fatal("Init returned nil cmd")
	}
}

func TestInstallModel_LoadStateRequiresFlash(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	state := &workspace.State{}
	state.CompletePhase("prep")
	state.CompletePhase("recon")
	// flash not complete
	state.Save(ws.StatePath())

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	cmd := model.runStep(installStepLoadState)
	msg := cmd().(tui.StepCompleteMsg)

	if msg.Err == nil {
		t.Error("expected error when flash phase not complete")
	}
}

func TestInstallModel_LoadStateSuccess(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	state := &workspace.State{}
	state.CompletePhase("prep")
	state.CompletePhase("recon")
	state.CompletePhase("flash")
	state.Save(ws.StatePath())

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	cmd := model.runStep(installStepLoadState)
	msg := cmd().(tui.StepCompleteMsg)

	if msg.Err != nil {
		t.Errorf("unexpected error: %v", msg.Err)
	}
}

func TestInstallModel_ConnectivityFailurePromtsRetry(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	// Connectivity fails
	newModel, _ := model.Update(installConnectivityMsg{err: &testError{msg: "connection refused"}})
	install := newModel.(InstallModel)

	if install.phaseState != installStateRetryConnectivity {
		t.Errorf("expected retry connectivity state, got %d", install.phaseState)
	}
}

func TestInstallModel_ConnectivityRetryContinue(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)
	model.phaseState = installStateRetryConnectivity

	newModel, _ := model.Update(tui.PromptResultMsg{Confirmed: true})
	install := newModel.(InstallModel)

	if install.phaseState != installStateWaitingBackup {
		t.Errorf("expected waiting backup state, got %d", install.phaseState)
	}
}

func TestInstallModel_ConnectivityRetryAbort(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)
	model.phaseState = installStateRetryConnectivity

	newModel, _ := model.Update(tui.PromptResultMsg{Confirmed: false})
	install := newModel.(InstallModel)

	if install.Err == nil {
		t.Error("expected error on connectivity abort")
	}
	if !install.done {
		t.Error("expected done on connectivity abort")
	}
}

func TestInstallModel_BackupMissingTriggersSkipConfirm(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	newModel, cmd := model.Update(installBackupVerifyMsg{err: &testError{msg: "backup not found"}})
	install := newModel.(InstallModel)

	if install.phaseState != installStateRetryBackup {
		t.Errorf("expected retry backup state, got %d", install.phaseState)
	}
	if cmd == nil {
		t.Error("expected danger confirm init command")
	}
}

func TestInstallModel_DryRunConnectivity(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	// In dry-run, connectivity step should succeed immediately
	cmd := model.runStep(installStepTestConnectivity)
	msg := cmd().(installConnectivityMsg)

	if msg.err != nil {
		t.Errorf("expected no error in dry-run connectivity, got: %v", msg.err)
	}
}

func TestInstallModel_DryRunBackupVerify(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	// In dry-run, backup verify should succeed
	cmd := model.runStep(installStepVerifyBackup)
	msg := cmd().(installBackupVerifyMsg)

	if msg.err != nil {
		t.Errorf("expected no error in dry-run backup verify, got: %v", msg.err)
	}
}

func TestInstallModel_DryRunBanner(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)

	view := model.View()
	if !contains(view.Content, "[DRY RUN]") {
		t.Error("expected [DRY RUN] in install banner")
	}
}

func TestInstallModel_WifiPromptContinues(t *testing.T) {
	ws := workspace.New(t.TempDir())
	ws.Init()

	svc := drySvc()
	model := NewInstallModel(ws, svc, false)
	model.phaseState = installStateWaitingWifi

	newModel, cmd := model.Update(tui.PromptResultMsg{Confirmed: true})
	install := newModel.(InstallModel)

	if install.phaseState != installStateRunning {
		t.Error("expected running state after wifi continue")
	}
	if cmd == nil {
		t.Error("expected command to run next step")
	}
}
