package cmd

import (
	"context"
	"fmt"

	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/ui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

// NewSnapshotCmd creates the "snapshot" subcommand.
func NewSnapshotCmd(deps func() (*workspace.Workspace, *logger.Logger)) *cobra.Command {
	return &cobra.Command{
		Use:   "snapshot <destination>",
		Short: "Copy workspace to external storage for persistence",
		Long:  "rsync the entire workspace to an external drive. Useful on Debian Live where everything is in RAM.",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ws, _ := deps()
			ctx := context.Background()
			dest := args[0]

			log := mustInitLogger(ws)
			runner := exec.NewRunner(log)

			ui.Header("SNAPSHOT")
			ui.Info("Source:      %s", ws.Base)
			ui.Info("Destination: %s", dest)
			fmt.Println()

			// Ensure source path ends with / for rsync semantics
			src := ws.Base
			if src[len(src)-1] != '/' {
				src += "/"
			}

			res, err := runner.Run(ctx, "rsync", "-av", "--progress", src, dest)
			if err != nil {
				return fmt.Errorf("rsync: %w", err)
			}
			if res.ExitCode != 0 {
				return fmt.Errorf("rsync failed (exit %d): %s", res.ExitCode, res.Stderr)
			}

			ui.Success("Snapshot complete: %s → %s", ws.Base, dest)
			return nil
		},
	}
}
