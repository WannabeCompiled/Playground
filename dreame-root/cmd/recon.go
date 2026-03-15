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

// NewReconCmd creates the "recon" subcommand.
func NewReconCmd(deps func() (*workspace.Workspace, *services.Services, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "recon",
		Short: "Guided FEL + fastboot recon to capture config value and data samples",
		Long:  "Phase 1: Enter FEL mode, boot to fastboot, capture config value and data samples for dustbuilder.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, svc, altScreen := deps()

			if svc.Logger == nil {
				var err error
				svc.Logger, err = logger.New(ws.LogsDir())
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: could not create log file: %v\n", err)
				}
			}

			model := phases.NewReconModel(ws, svc, altScreen)
			p := tea.NewProgram(model)
			finalModel, err := p.Run()
			if err != nil {
				return err
			}
			if m, ok := finalModel.(phases.ReconModel); ok && m.Err != nil {
				return m.Err
			}
			return nil
		},
	}
}
