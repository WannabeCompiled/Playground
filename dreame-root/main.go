package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"dreame-root/cmd"
	"dreame-root/internal/logger"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

func main() {
	var workspacePath string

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

	// Shared state created in PersistentPreRun and passed via context-like closure
	var ws *workspace.Workspace
	var log *logger.Logger

	rootCmd.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		ws = workspace.New(workspacePath)

		// Only initialize logger if workspace exists or we're running prep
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

	// Signal handling for graceful cleanup
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Fprintln(os.Stderr, "\nInterrupted. Cleaning up...")
		if log != nil {
			log.Close()
		}
		os.Exit(1)
	}()

	// Register subcommands — each gets workspace and logger via closure
	rootCmd.AddCommand(cmd.NewPrepCmd(func() (*workspace.Workspace, *logger.Logger) { return ws, log }))
	rootCmd.AddCommand(cmd.NewReconCmd(func() (*workspace.Workspace, *logger.Logger) { return ws, log }))
	rootCmd.AddCommand(cmd.NewFlashCmd(func() (*workspace.Workspace, *logger.Logger) { return ws, log }))
	rootCmd.AddCommand(cmd.NewInstallCmd(func() (*workspace.Workspace, *logger.Logger) { return ws, log }))
	rootCmd.AddCommand(cmd.NewSnapshotCmd(func() (*workspace.Workspace, *logger.Logger) { return ws, log }))
	rootCmd.AddCommand(cmd.NewStatusCmd(func() (*workspace.Workspace, *logger.Logger) { return ws, log }))

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
