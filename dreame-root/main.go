package main

import (
	"fmt"
	"os"
	"path/filepath"

	"dreame-root/cmd"
	"dreame-root/internal/download"
	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

func main() {
	var workspacePath string
	var noAltScreen bool
	var dryRun bool
	var slow bool
	var recordPath string
	var verbose bool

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
	rootCmd.PersistentFlags().BoolVar(&dryRun, "dry-run", false,
		"simulate all operations without executing real commands or downloads")
	rootCmd.PersistentFlags().BoolVar(&slow, "slow", false,
		"add artificial delays during dry-run so spinner animations are visible")
	rootCmd.PersistentFlags().StringVar(&recordPath, "record", "",
		"record all command executions to a JSON file for replay testing")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false,
		"show individual commands executed under each step")

	// Shared state created in PersistentPreRun and passed via closure
	var ws *workspace.Workspace
	var log *logger.Logger
	var svc *services.Services
	var recorder *exec.RecordingRunner

	rootCmd.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		ws = workspace.New(workspacePath)

		if ws.Exists() {
			var err error
			log, err = logger.New(ws.LogsDir())
			if err != nil {
				return fmt.Errorf("init logger: %w", err)
			}
		}

		if dryRun {
			dryRunner := exec.NewDryRunner(log)
			dryRunner.Slow = slow
			dryDl := download.NewDryDownloader(log)
			dryDl.Slow = slow
			svc = &services.Services{
				Runner:     dryRunner,
				Downloader: dryDl,
				Checker:    tui.DrySystemChecker{},
				Logger:     log,
				DryRun:     true,
			}
		} else {
			var runner exec.CmdRunner = exec.NewRunner(log)
			if recordPath != "" {
				rec := exec.NewRecordingRunner(runner, recordPath)
				recorder = rec
				runner = rec
			}
			svc = &services.Services{
				Runner:     runner,
				Downloader: download.NewHTTPDownloader(),
				Checker:    tui.RealSystemChecker{},
				Logger:     log,
			}
		}

		if verbose {
			cmdCh := make(chan string, 1)
			svc.Verbose = true
			svc.CmdCh = cmdCh
			svc.Runner = &exec.NotifyingRunner{
				Inner: svc.Runner,
				OnCmd: func(name string, args []string) {
					select {
					case cmdCh <- exec.FormatCmd(name, args):
					default:
					}
				},
			}
		}

		return nil
	}

	rootCmd.PersistentPostRunE = func(_ *cobra.Command, _ []string) error {
		// Save recording if active
		if recorder != nil {
			if err := recorder.Save(); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: could not save recording: %v\n", err)
			}
		}
		if log != nil {
			return log.Close()
		}
		return nil
	}

	// Deps closure returns workspace, services, and alt-screen preference
	deps3 := func() (*workspace.Workspace, *services.Services, bool) {
		return ws, svc, !noAltScreen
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
