package exec

import (
	"context"
	"strings"
)

// NotifyingRunner wraps any CmdRunner and calls OnCmd before each execution.
// This allows callers (e.g. the TUI) to observe which commands are being run
// without modifying Runner or DryRunner directly.
type NotifyingRunner struct {
	Inner CmdRunner
	OnCmd func(name string, args []string)
}

func (n *NotifyingRunner) Run(ctx context.Context, name string, args ...string) (*Result, error) {
	return n.RunInDir(ctx, "", name, args...)
}

func (n *NotifyingRunner) RunInDir(ctx context.Context, dir string, name string, args ...string) (*Result, error) {
	if n.OnCmd != nil {
		n.OnCmd(name, args)
	}
	return n.Inner.RunInDir(ctx, dir, name, args...)
}

// FormatCmd returns a human-readable string for a command invocation.
func FormatCmd(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}
