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

// NewPrepCmd creates the "prep" subcommand.
func NewPrepCmd(deps func() (*workspace.Workspace, *services.Services, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "prep",
		Short: "Install dependencies, download files, set up workspace",
		Long:  "Phase 0: Install system packages, download stage1 FEL package, Valetudo, and httpbridge. Set up udev rules and workspace.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, svc, altScreen := deps()

			// Ensure workspace exists for logger
			if err := ws.Init(); err != nil {
				return fmt.Errorf("init workspace: %w", err)
			}

			if svc.Logger == nil {
				var err error
				svc.Logger, err = logger.New(ws.LogsDir())
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: could not create log file: %v\n", err)
				}
			}

			model := phases.NewPrepModel(ws, svc, altScreen)
			p := tea.NewProgram(model)
			finalModel, err := p.Run()
			if err != nil {
				return err
			}
			if m, ok := finalModel.(phases.PrepModel); ok && m.Err != nil {
				return m.Err
			}
			return nil
		},
	}
}
