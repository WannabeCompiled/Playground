package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateLoadSave(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")

	// Load from non-existent file returns zero state
	state, err := LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState from non-existent: %v", err)
	}
	if state.ConfigValue != "" {
		t.Errorf("expected empty config, got %q", state.ConfigValue)
	}

	// Set some values and save
	state.ConfigValue = "abc123"
	state.RobotModel = "dreame.vacuum.r2338"
	if err := state.CompletePhase("prep"); err != nil {
		t.Fatalf("CompletePhase: %v", err)
	}

	if err := state.Save(statePath); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Verify file was created
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("state.json not created: %v", err)
	}

	// Reload and verify
	loaded, err := LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if loaded.ConfigValue != "abc123" {
		t.Errorf("config = %q, want %q", loaded.ConfigValue, "abc123")
	}
	if loaded.RobotModel != "dreame.vacuum.r2338" {
		t.Errorf("robot = %q, want %q", loaded.RobotModel, "dreame.vacuum.r2338")
	}
	if !loaded.IsPhaseComplete("prep") {
		t.Error("prep should be complete")
	}
	if loaded.IsPhaseComplete("recon") {
		t.Error("recon should not be complete")
	}
}

func TestPhaseCompletion(t *testing.T) {
	state := &State{}

	phases := []string{"prep", "recon", "flash", "install"}
	for _, p := range phases {
		if state.IsPhaseComplete(p) {
			t.Errorf("%s should not be complete initially", p)
		}

		if err := state.CompletePhase(p); err != nil {
			t.Fatalf("CompletePhase(%s): %v", p, err)
		}

		if !state.IsPhaseComplete(p) {
			t.Errorf("%s should be complete after CompletePhase", p)
		}
	}

	// Unknown phase
	if err := state.CompletePhase("unknown"); err == nil {
		t.Error("expected error for unknown phase")
	}
}
