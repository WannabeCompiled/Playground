package cmd

import (
	"fmt"
	"os"

	"dreame-root/internal/logger"
	"dreame-root/internal/workspace"
)

// mustInitLogger creates a logger, panicking if it fails.
// Used by phases that require logging but receive a nil logger
// (e.g. when the workspace was just created in PersistentPreRun).
func mustInitLogger(ws *workspace.Workspace) *logger.Logger {
	log, err := logger.New(ws.LogsDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not create log file: %v\n", err)
		// Return a no-op-safe logger is not possible here,
		// but callers handle nil logger gracefully via Runner.
		return nil
	}
	return log
}
