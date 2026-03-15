package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"dreame-root/internal/download"
	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/safety"
	"dreame-root/internal/ui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

const (
	stage1URL     = "https://builder.dontvacuum.me/nextgen/dust-fel-mr813.tar.gz"
	valetudoURL   = "https://github.com/Hypfer/Valetudo/releases/latest/download/valetudo-aarch64"
	httpbridgeURL = "https://github.com/Hypfer/valetudo-helper-httpbridge/releases/latest/download/valetudo-helper-httpbridge-amd64"

	udevRulesPath = "/etc/udev/rules.d/99-dreame-root.rules"
	udevRules     = `# Allwinner FEL mode (sunxi-tools)
SUBSYSTEM=="usb", ATTR{idVendor}=="1f3a", ATTR{idProduct}=="efe8", MODE="0666", GROUP="plugdev"
# Android fastboot
SUBSYSTEM=="usb", ATTR{idVendor}=="18d1", ATTR{idProduct}=="d00d", MODE="0666", GROUP="plugdev"
`
)

// NewPrepCmd creates the "prep" subcommand.
func NewPrepCmd(deps func() (*workspace.Workspace, *logger.Logger)) *cobra.Command {
	return &cobra.Command{
		Use:   "prep",
		Short: "Install dependencies, download files, set up workspace",
		Long:  "Phase 0: Install system packages, download stage1 FEL package, Valetudo, and httpbridge. Set up udev rules and workspace.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, _ := deps()
			ctx := context.Background()
			totalSteps := 10

			ui.Banner("PHASE 0: PREP")

			// 1. Safety checks
			ui.Step(1, totalSteps, "Running safety checks...")
			if err := safety.RequireRoot(); err != nil {
				return err
			}
			ui.Success("Running as root")

			if vmWarn := safety.DetectVM(); vmWarn != "" {
				ui.Warn(vmWarn)
			}

			if err := safety.CheckUSBControllers(); err != nil {
				return err
			}
			ui.Success("USB controllers available")

			// 2. Install packages
			ui.Step(2, totalSteps, "Installing system packages...")
			packages := []string{"sunxi-tools", "android-sdk-platform-tools", "zip", "unzip", "wget", "curl", "openssh-client"}
			runner := exec.NewRunner(mustInitLogger(ws))
			aptArgs := append([]string{"install", "-y"}, packages...)
			res, err := runner.Run(ctx, "apt-get", aptArgs...)
			if err != nil {
				return fmt.Errorf("apt-get install: %w", err)
			}
			if res.ExitCode != 0 {
				return fmt.Errorf("apt-get install failed: %s", res.Stderr)
			}
			ui.Success("Packages installed")

			// 3. Verify tools
			ui.Step(3, totalSteps, "Verifying tool versions...")
			state, err := workspace.LoadState(ws.StatePath())
			if err != nil {
				return fmt.Errorf("load state: %w", err)
			}

			felRes, err := runner.Run(ctx, "sunxi-fel", "--version")
			if err != nil {
				// sunxi-fel may not have --version, try just running it
				felRes, err = runner.Run(ctx, "sunxi-fel")
				if err != nil {
					return fmt.Errorf("sunxi-fel not found: %w", err)
				}
			}
			felVersion := strings.TrimSpace(felRes.Stdout + felRes.Stderr)
			ui.Info("sunxi-fel: %s", firstLine(felVersion))

			fbRes, err := runner.Run(ctx, "fastboot", "--version")
			if err != nil {
				return fmt.Errorf("fastboot not found: %w", err)
			}
			fbVersion := strings.TrimSpace(fbRes.Stdout)
			ui.Info("fastboot: %s", firstLine(fbVersion))

			state.ToolVersions.SunxiFel = firstLine(felVersion)
			state.ToolVersions.Fastboot = firstLine(fbVersion)

			// 4. Create workspace
			ui.Step(4, totalSteps, "Creating workspace directories...")
			if err := ws.Init(); err != nil {
				return fmt.Errorf("init workspace: %w", err)
			}
			ui.Success("Workspace ready at %s", ws.Base)

			// Re-init logger now that workspace exists
			log := mustInitLogger(ws)
			runner = exec.NewRunner(log)

			// 5. Download stage1 FEL package
			ui.Step(5, totalSteps, "Downloading stage1 FEL package...")
			fsblPath := ws.Path("stage1", "fsbl_ddr4.bin")
			if download.FileExists(fsblPath, 1000, 0) {
				ui.Info("Stage1 files already exist, skipping download")
			} else {
				if err := download.ExtractTarGz(ctx, stage1URL, ws.Stage1Dir(), nil); err != nil {
					return fmt.Errorf("download stage1: %w", err)
				}
				ui.Success("Stage1 FEL package extracted")
			}

			// 6. Download valetudo-helper-httpbridge
			ui.Step(6, totalSteps, "Downloading valetudo-helper-httpbridge...")
			httpbridgePath := ws.Path("valetudo", "valetudo-helper-httpbridge")
			if download.FileExists(httpbridgePath, 1000, 0) {
				ui.Info("httpbridge already exists, skipping download")
			} else {
				if err := download.File(ctx, httpbridgeURL, httpbridgePath, 0, 0, nil); err != nil {
					return fmt.Errorf("download httpbridge: %w", err)
				}
				if err := os.Chmod(httpbridgePath, 0o755); err != nil {
					return fmt.Errorf("chmod httpbridge: %w", err)
				}
				ui.Success("httpbridge downloaded")
			}

			// 7. Download Valetudo binary
			ui.Step(7, totalSteps, "Downloading Valetudo (aarch64)...")
			valetudoPath := ws.Path("valetudo", "valetudo")
			if download.FileExists(valetudoPath, 1000, 0) {
				ui.Info("Valetudo binary already exists, skipping download")
			} else {
				if err := download.File(ctx, valetudoURL, valetudoPath, 0, 0, nil); err != nil {
					return fmt.Errorf("download valetudo: %w", err)
				}
				if err := os.Chmod(valetudoPath, 0o755); err != nil {
					return fmt.Errorf("chmod valetudo: %w", err)
				}
				ui.Success("Valetudo downloaded")
			}

			// 8. Udev rules
			ui.Step(8, totalSteps, "Setting up udev rules...")
			if err := os.WriteFile(udevRulesPath, []byte(udevRules), 0o644); err != nil {
				return fmt.Errorf("write udev rules: %w", err)
			}
			udevRes, err := runner.Run(ctx, "udevadm", "control", "--reload-rules")
			if err != nil {
				ui.Warn("udevadm reload failed: %v", err)
			} else if udevRes.ExitCode != 0 {
				ui.Warn("udevadm reload returned exit %d", udevRes.ExitCode)
			}
			trigRes, err := runner.Run(ctx, "udevadm", "trigger")
			if err != nil {
				ui.Warn("udevadm trigger failed: %v", err)
			} else if trigRes.ExitCode != 0 {
				ui.Warn("udevadm trigger returned exit %d", trigRes.ExitCode)
			}
			ui.Success("Udev rules installed")

			// 9. Generate workspace README
			ui.Step(9, totalSteps, "Generating workspace README...")
			readme := fmt.Sprintf(`# Dreame X40 Ultra — Valetudo Rooting Workspace

Created by dreame-root prep.

## Directory Layout

- stage1/     — Stage1 FEL package (fsbl, payload)
- samples/    — Recon data samples
- dustbuilder/ — Dustbuilder firmware zip contents
- valetudo/   — Valetudo binary and httpbridge
- backups/    — Robot backups
- logs/       — Operation logs

## Reference URLs

- Valetudo: https://valetudo.cloud
- Dustbuilder: https://builder.dontvacuum.me
- Rooting guide: https://valetudo.cloud/pages/installation/dreame.html#fastboot
`)
			if err := os.WriteFile(ws.Path("README.md"), []byte(readme), 0o644); err != nil {
				return fmt.Errorf("write README: %w", err)
			}

			// 10. Save state
			ui.Step(10, totalSteps, "Saving state...")
			state.RobotModel = "dreame.vacuum.r2338"
			if err := state.CompletePhase("prep"); err != nil {
				return fmt.Errorf("complete phase: %w", err)
			}
			if err := state.Save(ws.StatePath()); err != nil {
				return fmt.Errorf("save state: %w", err)
			}

			ui.Banner("PREP COMPLETE")
			ui.Success("Workspace ready at: %s", ws.Base)
			ui.Info("Log file: %s", log.LogFile())
			ui.Info("")
			ui.Info("Since you're on Debian Live (ephemeral), consider running:")
			ui.Info("  dreame-root snapshot /media/<your-usb-drive>")
			ui.Info("")
			ui.Info("Next step: dreame-root recon")

			return nil
		},
	}
}

func mustInitLogger(ws *workspace.Workspace) *logger.Logger {
	log, err := logger.New(ws.LogsDir())
	if err != nil {
		// Fall back to a logger that only writes to stdout
		fmt.Fprintf(os.Stderr, "Warning: could not create log file: %v\n", err)
		log, _ = logger.New(os.TempDir())
	}
	return log
}

func firstLine(s string) string {
	lines := strings.Split(s, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			return l
		}
	}
	return s
}
