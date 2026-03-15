package main

import (
	"fmt"
	"os"
	"path/filepath"

	"dreame-root/cmd"
	"dreame-root/internal/logger"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

func main() {
	var workspacePath string
	var noAltScreen bool

	rootCmd := &cobra.Command{
		Use:   "dreame-root",
		Short: "Dreame X40 Ultra Valetudo rooting automation tool",
		Long: `dreame-root automates and guides the Dreame X40 Ultra Valetudo rooting process.
It runs on a Debian 13 Live (x86_64) environment and orchestrates sunxi-fel
and fastboot commands with safety gates.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = "/root"
	}
	defaultWorkspace := filepath.Join(home, "dreame-workspace")

	rootCmd.PersistentFlags().StringVar(&workspacePath, "workspace", defaultWorkspace,
		"workspace directory path")
	rootCmd.PersistentFlags().BoolVar(&noAltScreen, "no-alt-screen", false,
		"disable alt-screen mode (useful for VHS recording)")

	// Shared state created in PersistentPreRun and passed via closure
	var ws *workspace.Workspace
	var log *logger.Logger

	rootCmd.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		ws = workspace.New(workspacePath)

		if ws.Exists() {
			var err error
			log, err = logger.New(ws.LogsDir())
			if err != nil {
				return fmt.Errorf("init logger: %w", err)
			}
		}

		return nil
	}

	rootCmd.PersistentPostRunE = func(_ *cobra.Command, _ []string) error {
		if log != nil {
			return log.Close()
		}
		return nil
	}

	// Deps closure returns workspace, logger, and alt-screen preference
	deps3 := func() (*workspace.Workspace, *logger.Logger, bool) {
		return ws, log, !noAltScreen
	}
	deps2 := func() (*workspace.Workspace, *logger.Logger) {
		return ws, log
	}

	// Register subcommands
	rootCmd.AddCommand(cmd.NewPrepCmd(deps3))
	rootCmd.AddCommand(cmd.NewReconCmd(deps3))
	rootCmd.AddCommand(cmd.NewFlashCmd(deps3))
	rootCmd.AddCommand(cmd.NewInstallCmd(deps3))
	rootCmd.AddCommand(cmd.NewSnapshotCmd(deps2))
	rootCmd.AddCommand(cmd.NewStatusCmd(deps2))

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
