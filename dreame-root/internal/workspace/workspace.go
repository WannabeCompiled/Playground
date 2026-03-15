package workspace

import (
	"fmt"
	"os"
	"path/filepath"
)

// Workspace manages the directory layout for the rooting process.
type Workspace struct {
	Base string
}

// New creates a Workspace rooted at the given base path.
func New(base string) *Workspace {
	return &Workspace{Base: base}
}

// subdirectories defines the workspace layout.
var subdirectories = []string{
	"logs",
	"stage1",
	"samples",
	"dustbuilder",
	"valetudo",
	"backups",
}

// Init creates the workspace directory tree. Idempotent.
func (w *Workspace) Init() error {
	for _, dir := range subdirectories {
		p := filepath.Join(w.Base, dir)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", p, err)
		}
	}
	return nil
}

// Path resolves a relative path within the workspace.
func (w *Workspace) Path(parts ...string) string {
	elems := append([]string{w.Base}, parts...)
	return filepath.Join(elems...)
}

// LogsDir returns the logs directory path.
func (w *Workspace) LogsDir() string {
	return w.Path("logs")
}

// Stage1Dir returns the stage1 FEL package directory.
func (w *Workspace) Stage1Dir() string {
	return w.Path("stage1")
}

// SamplesDir returns the samples directory.
func (w *Workspace) SamplesDir() string {
	return w.Path("samples")
}

// DustbuilderDir returns the dustbuilder firmware directory.
func (w *Workspace) DustbuilderDir() string {
	return w.Path("dustbuilder")
}

// ValetudoDir returns the valetudo directory.
func (w *Workspace) ValetudoDir() string {
	return w.Path("valetudo")
}

// BackupsDir returns the backups directory.
func (w *Workspace) BackupsDir() string {
	return w.Path("backups")
}

// StatePath returns the path to state.json.
func (w *Workspace) StatePath() string {
	return w.Path("state.json")
}

// Exists checks whether the workspace base directory exists.
func (w *Workspace) Exists() bool {
	info, err := os.Stat(w.Base)
	return err == nil && info.IsDir()
}
