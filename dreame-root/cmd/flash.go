package cmd

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"dreame-root/internal/logger"
	"dreame-root/internal/services"
	"dreame-root/internal/tui/phases"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

// NewFlashCmd creates the "flash" subcommand.
func NewFlashCmd(deps func() (*workspace.Workspace, *services.Services, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "flash <zip-path>",
		Short: "Flash rooted firmware (DANGER: can brick device if interrupted)",
		Long:  "Phase 2: Unpack dustbuilder firmware, enter FEL mode, flash via fastboot with safety gates.",
		Args: func(cmd *cobra.Command, args []string) error {
			// In dry-run mode, the zip path is optional since we create placeholders
			dryRun, _ := cmd.Root().Flags().GetBool("dry-run")
			if !dryRun && len(args) != 1 {
				return fmt.Errorf("requires exactly 1 arg (the dustbuilder zip path)")
			}
			return nil
		},
		RunE: func(_ *cobra.Command, args []string) error {
			ws, svc, altScreen := deps()

			if svc.Logger == nil {
				var err error
				svc.Logger, err = logger.New(ws.LogsDir())
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: could not create log file: %v\n", err)
				}
			}

			zipPath := ""
			if len(args) > 0 {
				zipPath = args[0]
			}
			model := phases.NewFlashModel(ws, svc, altScreen, zipPath)
			p := tea.NewProgram(model)
			finalModel, err := p.Run()
			if err != nil {
				return err
			}
			if m, ok := finalModel.(phases.FlashModel); ok && m.Err != nil {
				return m.Err
			}
			return nil
		},
	}
}
