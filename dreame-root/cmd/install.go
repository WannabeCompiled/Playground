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

// NewInstallCmd creates the "install" subcommand.
func NewInstallCmd(deps func() (*workspace.Workspace, *services.Services, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Guide Valetudo installation on the rooted robot",
		Long:  "Phase 3: Start httpbridge, guide SSH backup, install Valetudo, check for known issues.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, svc, altScreen := deps()

			if svc.Logger == nil {
				var err error
				svc.Logger, err = logger.New(ws.LogsDir())
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: could not create log file: %v\n", err)
				}
			}

			model := phases.NewInstallModel(ws, svc, altScreen)
			p := tea.NewProgram(model)
			finalModel, err := p.Run()
			if err != nil {
				return err
			}
			if m, ok := finalModel.(phases.InstallModel); ok && m.Err != nil {
				return m.Err
			}
			return nil
		},
	}
}
