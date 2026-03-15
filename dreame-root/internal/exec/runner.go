package exec

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"time"

	"dreame-root/internal/logger"
)

// Result holds the output of a command execution.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
}

// CmdRunner is the interface for executing subprocesses.
// Implementations include Runner (real), DryRunner (simulation), and PlaybackRunner (replay).
type CmdRunner interface {
	Run(ctx context.Context, name string, args ...string) (*Result, error)
	RunInDir(ctx context.Context, dir string, name string, args ...string) (*Result, error)
}

// Runner executes subprocesses with logging and timeout support.
type Runner struct {
	log *logger.Logger
}

// NewRunner creates a runner with the given logger.
func NewRunner(log *logger.Logger) *Runner {
	return &Runner{log: log}
}

// Run executes a command and returns a structured result.
// If ctx has a deadline, the command will be killed when the deadline expires.
func (r *Runner) Run(ctx context.Context, name string, args ...string) (*Result, error) {
	return r.RunInDir(ctx, "", name, args...)
}

// RunInDir executes a command in the specified working directory.
func (r *Runner) RunInDir(ctx context.Context, dir string, name string, args ...string) (*Result, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
	duration := time.Since(start)

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			// Command not found or other OS-level error
			r.log.LogExec(name, args, -1, duration, stdout.String(), stderr.String())
			return nil, fmt.Errorf("exec %s: %w", name, err)
		}
	}

	r.log.LogExec(name, args, exitCode, duration, stdout.String(), stderr.String())

	return &Result{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
		Duration: duration,
	}, nil
}
