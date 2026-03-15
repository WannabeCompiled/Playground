package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"dreame-root/internal/logger"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

// NewStatusCmd creates the "status" subcommand.
func NewStatusCmd(deps func() (*workspace.Workspace, *logger.Logger)) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show workspace state, completed phases, and config values",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, _ := deps()

			state, err := workspace.LoadState(ws.StatePath())
			if err != nil {
				return fmt.Errorf("load state: %w", err)
			}

			fmt.Println()
			fmt.Println(tui.StyleBold.Render("WORKSPACE STATUS"))
			fmt.Printf("  Workspace: %s\n", ws.Base)
			fmt.Printf("  Robot:     %s\n", valueOrNA(state.RobotModel))
			fmt.Println()

			// Phases
			fmt.Println(tui.StyleBold.Render("PHASES"))
			phases := []struct {
				name   string
				status workspace.PhaseStatus
			}{
				{"prep", state.Phases.Prep},
				{"recon", state.Phases.Recon},
				{"flash", state.Phases.Flash},
				{"install", state.Phases.Install},
			}

			for _, p := range phases {
				if p.status.Completed {
					line := fmt.Sprintf("  %s %-10s", tui.IconCheck, p.name)
					if p.status.Timestamp != nil {
						line += fmt.Sprintf("  %s", p.status.Timestamp.Format("2006-01-02 15:04:05 UTC"))
					}
					fmt.Println(tui.StyleSuccess.Render(line))
				} else {
					fmt.Println(tui.StyleError.Render(fmt.Sprintf("  %s %-10s  not completed", tui.IconCross, p.name)))
				}
			}
			fmt.Println()

			// Config values
			if state.ConfigValue != "" || state.Files.CheckValue != "" {
				fmt.Println(tui.StyleBold.Render("CONFIG VALUES"))
				if state.ConfigValue != "" {
					fmt.Printf("  Config: %s\n", state.ConfigValue)
				}
				if state.Files.CheckValue != "" {
					fmt.Printf("  Check:  %s\n", state.Files.CheckValue)
				}
				if state.DustVersion != "" {
					fmt.Printf("  Dust:   %s\n", state.DustVersion)
				}
				fmt.Println()
			}

			// Tool versions
			if state.ToolVersions.SunxiFel != "" || state.ToolVersions.Fastboot != "" {
				fmt.Println(tui.StyleBold.Render("TOOL VERSIONS"))
				if state.ToolVersions.SunxiFel != "" {
					fmt.Printf("  sunxi-fel: %s\n", state.ToolVersions.SunxiFel)
				}
				if state.ToolVersions.Fastboot != "" {
					fmt.Printf("  fastboot:  %s\n", state.ToolVersions.Fastboot)
				}
				fmt.Println()
			}

			// File inventory
			fmt.Println(tui.StyleBold.Render("FILE INVENTORY"))
			printFileInventory(ws)

			return nil
		},
	}
}

func valueOrNA(s string) string {
	if s == "" {
		return "n/a"
	}
	return s
}

func printFileInventory(ws *workspace.Workspace) {
	dirs := []struct {
		name string
		path string
	}{
		{"stage1", ws.Stage1Dir()},
		{"samples", ws.SamplesDir()},
		{"dustbuilder", ws.DustbuilderDir()},
		{"valetudo", ws.ValetudoDir()},
		{"backups", ws.BackupsDir()},
	}

	for _, d := range dirs {
		entries, err := os.ReadDir(d.path)
		if err != nil {
			continue
		}
		if len(entries) == 0 {
			continue
		}
		fmt.Printf("  %s/\n", d.name)
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				continue
			}
			sizeMB := float64(info.Size()) / (1024 * 1024)
			if sizeMB >= 1 {
				fmt.Printf("    %-40s  %.1f MB\n", filepath.Base(e.Name()), sizeMB)
			} else {
				fmt.Printf("    %-40s  %d B\n", filepath.Base(e.Name()), info.Size())
			}
		}
	}
}
