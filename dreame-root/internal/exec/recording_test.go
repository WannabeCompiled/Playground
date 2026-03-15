package exec

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPlaybackRunner_HappyPath(t *testing.T) {
	entries := []RecordEntry{
		{Command: "sunxi-fel", Args: []string{"ver"}, Stdout: "AWUSBFEX test", ExitCode: 0},
		{Command: "fastboot", Args: []string{"devices"}, Stdout: "ABC123\tfastboot", ExitCode: 0},
	}

	runner := NewPlaybackRunnerFromEntries(entries)

	// First call matches
	res, err := runner.Run(context.Background(), "sunxi-fel", "ver")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Stdout != "AWUSBFEX test" {
		t.Errorf("unexpected stdout: %q", res.Stdout)
	}

	// Second call matches
	res, err = runner.Run(context.Background(), "fastboot", "devices")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Stdout != "ABC123\tfastboot" {
		t.Errorf("unexpected stdout: %q", res.Stdout)
	}

	if runner.Remaining() != 0 {
		t.Errorf("expected 0 remaining, got %d", runner.Remaining())
	}
}

func TestPlaybackRunner_Exhausted(t *testing.T) {
	runner := NewPlaybackRunnerFromEntries(nil)
	_, err := runner.Run(context.Background(), "anything")
	if err == nil {
		t.Fatal("expected error when playback exhausted")
	}
}

func TestPlaybackRunner_Mismatch(t *testing.T) {
	entries := []RecordEntry{
		{Command: "sunxi-fel", Args: []string{"ver"}, Stdout: "test", ExitCode: 0},
	}
	runner := NewPlaybackRunnerFromEntries(entries)
	_, err := runner.Run(context.Background(), "fastboot", "ver")
	if err == nil {
		t.Fatal("expected error on command mismatch")
	}
}

func TestRecordingRunner_SaveLoad(t *testing.T) {
	tmpDir := t.TempDir()
	recordFile := filepath.Join(tmpDir, "recording.json")

	inner := NewDryRunner(nil)
	rec := NewRecordingRunner(inner, recordFile)

	// Execute some commands
	rec.Run(context.Background(), "sunxi-fel", "ver")
	rec.Run(context.Background(), "fastboot", "devices")

	// Save
	if err := rec.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	// Verify file exists
	data, err := os.ReadFile(recordFile)
	if err != nil {
		t.Fatalf("read recording: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("recording file is empty")
	}

	// Load and replay
	pb, err := NewPlaybackRunner(recordFile)
	if err != nil {
		t.Fatalf("load playback: %v", err)
	}

	res, err := pb.Run(context.Background(), "sunxi-fel", "ver")
	if err != nil {
		t.Fatalf("playback error: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}

	if pb.Remaining() != 1 {
		t.Errorf("expected 1 remaining, got %d", pb.Remaining())
	}
}
