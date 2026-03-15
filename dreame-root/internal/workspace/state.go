package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// PhaseStatus tracks completion of a rooting phase.
type PhaseStatus struct {
	Completed bool       `json:"completed"`
	Timestamp *time.Time `json:"timestamp"`
}

// FileInfo tracks a downloaded or generated file.
type FileInfo struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// ToolVersions stores versions of required tools.
type ToolVersions struct {
	SunxiFel string `json:"sunxi_fel"`
	Fastboot string `json:"fastboot"`
}

// State is the persistent workspace state serialized to state.json.
type State struct {
	RobotModel  string `json:"robot_model"`
	ConfigValue string `json:"config_value"`
	DustVersion string `json:"dust_version"`
	Phases      struct {
		Prep    PhaseStatus `json:"prep"`
		Recon   PhaseStatus `json:"recon"`
		Flash   PhaseStatus `json:"flash"`
		Install PhaseStatus `json:"install"`
	} `json:"phases"`
	Files struct {
		SamplesZip FileInfo `json:"samples_zip"`
		BackupTar  FileInfo `json:"backup_tar"`
		CheckValue string   `json:"check_value"`
	} `json:"files"`
	ToolVersions ToolVersions `json:"tool_versions"`
}

// LoadState reads state.json from the workspace. Returns zero state if file doesn't exist.
func LoadState(statePath string) (*State, error) {
	data, err := os.ReadFile(statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{}, nil
		}
		return nil, fmt.Errorf("read state: %w", err)
	}

	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse state: %w", err)
	}
	return &s, nil
}

// Save writes state.json atomically (write to temp file, then rename).
func (s *State) Save(statePath string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}

	dir := filepath.Dir(statePath)
	tmp, err := os.CreateTemp(dir, "state-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return fmt.Errorf("write temp state: %w", err)
	}

	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("close temp state: %w", err)
	}

	if err := os.Rename(tmp.Name(), statePath); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("rename state: %w", err)
	}

	return nil
}

// CompletePhase marks a phase as completed with the current timestamp.
func (s *State) CompletePhase(phase string) error {
	now := time.Now().UTC()
	switch phase {
	case "prep":
		s.Phases.Prep = PhaseStatus{Completed: true, Timestamp: &now}
	case "recon":
		s.Phases.Recon = PhaseStatus{Completed: true, Timestamp: &now}
	case "flash":
		s.Phases.Flash = PhaseStatus{Completed: true, Timestamp: &now}
	case "install":
		s.Phases.Install = PhaseStatus{Completed: true, Timestamp: &now}
	default:
		return fmt.Errorf("unknown phase: %s", phase)
	}
	return nil
}

// ComputeFileInfo populates a FileInfo with path, size, and SHA256 hash.
func ComputeFileInfo(filePath, relPath string) (FileInfo, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return FileInfo{}, fmt.Errorf("open %s: %w", filePath, err)
	}
	defer f.Close()

	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return FileInfo{}, fmt.Errorf("hash %s: %w", filePath, err)
	}

	return FileInfo{
		Path:   relPath,
		Size:   size,
		SHA256: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// IsPhaseComplete checks if a phase has been completed.
func (s *State) IsPhaseComplete(phase string) bool {
	switch phase {
	case "prep":
		return s.Phases.Prep.Completed
	case "recon":
		return s.Phases.Recon.Completed
	case "flash":
		return s.Phases.Flash.Completed
	case "install":
		return s.Phases.Install.Completed
	default:
		return false
	}
}
