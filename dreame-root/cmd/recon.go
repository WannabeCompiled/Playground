package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"

	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/ui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

// NewReconCmd creates the "recon" subcommand.
func NewReconCmd(deps func() (*workspace.Workspace, *logger.Logger, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "recon",
		Short: "Guided FEL + fastboot recon to capture config value and data samples",
		Long:  "Phase 1: Enter FEL mode, boot to fastboot, capture config value and data samples for dustbuilder.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, _, _ := deps()
			ctx := context.Background()
			totalSteps := 15

			// 1. Load and verify state
			state, err := workspace.LoadState(ws.StatePath())
			if err != nil {
				return fmt.Errorf("load state: %w", err)
			}
			if !state.IsPhaseComplete("prep") {
				return fmt.Errorf("prep phase not complete. Run 'dreame-root prep' first")
			}

			log := mustInitLogger(ws)
			runner := exec.NewRunner(log)
			fel := exec.NewFEL(runner)
			fb := exec.NewFastboot(runner, ws.SamplesDir())

			ui.Banner("PHASE 1: RECON")

			// 2. FEL entry instructions
			ui.Step(1, totalSteps, "Prepare to enter FEL mode")
			ui.Header("PHYSICAL STEPS TO ENTER FEL MODE")
			fmt.Println(`  1. Plug breakout PCB into robot debug connector
  2. Ensure USB OTG ID Jumper is NOT set
  3. Plug USB cable into breakout PCB Micro USB port (don't connect to laptop yet)
  4. Press and hold PCB button
  5. While holding PCB button, also press and hold robot power button
  6. After 5 seconds, release robot power button (keep holding PCB button)
  7. Hold PCB button for 3 more seconds, then release
  8. Robot button LEDs should pulse
  9. Now plug USB cable into laptop`)
			fmt.Println()
			fmt.Print("Press Enter when ready...")
			bufio.NewReader(os.Stdin).ReadString('\n')

			// 3. Verify FEL
			ui.Step(2, totalSteps, "Verifying FEL connection...")
			for {
				if err := fel.Verify(ctx); err != nil {
					ui.Error("FEL verification failed: %v", err)
					fmt.Print("Retry? (y/n): ")
					input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
					if input[0] != 'y' && input[0] != 'Y' {
						return fmt.Errorf("FEL verification aborted by user")
					}
					continue
				}
				break
			}
			ui.Success("FEL device detected")

			// 4. Boot to fastboot
			ui.Step(3, totalSteps, "Booting to fastboot via FEL...")
			fsblPath := ws.Path("stage1", "fsbl_ddr4.bin")
			payloadPath := ws.Path("stage1", "payload.bin")
			if err := fel.BootToFastboot(ctx, fsblPath, payloadPath, fb); err != nil {
				return fmt.Errorf("boot to fastboot: %w", err)
			}
			ui.Success("Fastboot mode active")

			// 5. Get dust version
			ui.Step(4, totalSteps, "Getting dust version...")
			dustVer, err := fb.GetVar(ctx, "dustversion")
			if err != nil {
				ui.Warn("Could not get dustversion: %v", err)
			} else {
				state.DustVersion = dustVer
				ui.Info("Dust version: %s", dustVer)
			}

			// 6. Get config value
			ui.Step(5, totalSteps, "Getting config value...")
			configVal, err := fb.GetVar(ctx, "config")
			if err != nil {
				return fmt.Errorf("get config value: %w", err)
			}
			state.ConfigValue = configVal

			ui.Banner("SAVE THIS CONFIG VALUE")
			fmt.Printf("  Config: %s\n\n", configVal)
			ui.Warn("Write this down! You need it for dustbuilder.")

			// 7-11. Sample data
			ui.Step(6, totalSteps, "Sampling data (dustx100.bin, ~400MB)...")
			if _, err := fb.GetStaged(ctx, ws.Path("samples", "dustx100.bin")); err != nil {
				return fmt.Errorf("get_staged dustx100: %w", err)
			}
			if err := verifySampleSize(ws.Path("samples", "dustx100.bin")); err != nil {
				return err
			}
			ui.Success("dustx100.bin captured")

			ui.Step(7, totalSteps, "Running oem stage1...")
			if _, err := fb.RunChecked(ctx, "oem", "stage1"); err != nil {
				return fmt.Errorf("oem stage1: %w", err)
			}

			ui.Step(8, totalSteps, "Sampling data (dustx101.bin, ~400MB)...")
			if _, err := fb.GetStaged(ctx, ws.Path("samples", "dustx101.bin")); err != nil {
				return fmt.Errorf("get_staged dustx101: %w", err)
			}
			if err := verifySampleSize(ws.Path("samples", "dustx101.bin")); err != nil {
				return err
			}
			ui.Success("dustx101.bin captured")

			ui.Step(9, totalSteps, "Running oem stage2...")
			if _, err := fb.RunChecked(ctx, "oem", "stage2"); err != nil {
				return fmt.Errorf("oem stage2: %w", err)
			}

			ui.Step(10, totalSteps, "Sampling data (dustx102.bin, ~400MB)...")
			if _, err := fb.GetStaged(ctx, ws.Path("samples", "dustx102.bin")); err != nil {
				return fmt.Errorf("get_staged dustx102: %w", err)
			}
			if err := verifySampleSize(ws.Path("samples", "dustx102.bin")); err != nil {
				return err
			}
			ui.Success("dustx102.bin captured")

			// 12. Package samples
			ui.Step(11, totalSteps, "Packaging samples zip...")
			zipPath := ws.Path("samples", "dreame_x40ultra_samples.zip")
			zipRunner := exec.NewRunner(log)
			zipRes, err := zipRunner.RunInDir(ctx, ws.SamplesDir(), "zip",
				zipPath, "dustx100.bin", "dustx101.bin", "dustx102.bin")
			if err != nil {
				return fmt.Errorf("zip samples: %w", err)
			}
			if zipRes.ExitCode != 0 {
				return fmt.Errorf("zip failed: %s", zipRes.Stderr)
			}
			ui.Success("Samples packaged: %s", zipPath)

			// 13. Copy to backups
			ui.Step(12, totalSteps, "Copying samples zip to backups...")
			backupZipPath := ws.Path("backups", "dreame_x40ultra_samples.zip")
			data, err := os.ReadFile(zipPath)
			if err != nil {
				return fmt.Errorf("read samples zip: %w", err)
			}
			if err := os.WriteFile(backupZipPath, data, 0o644); err != nil {
				return fmt.Errorf("write backup zip: %w", err)
			}

			// Update state with file info
			info, err := os.Stat(zipPath)
			if err != nil {
				return fmt.Errorf("stat samples zip: %w", err)
			}
			state.Files.SamplesZip.Path = "samples/dreame_x40ultra_samples.zip"
			state.Files.SamplesZip.Size = info.Size()

			// 14. Instructions
			ui.Step(13, totalSteps, "Recon complete!")
			fmt.Println()
			ui.Header("NEXT STEPS")
			fmt.Println(`  1. Power off the robot: hold power button for 15 seconds
  2. Unplug USB cable
  3. Go to https://builder.dontvacuum.me
  4. Select robot model: Dreame X40 Ultra
  5. Enter config value:`, configVal)
			fmt.Println(`  6. Select "Create FEL image (for initial rooting via USB)"
  7. Submit and wait for email with download link
  8. If config value is rejected, upload samples zip to:
     https://check.builder.dontvacuum.me/`)
			fmt.Println()
			ui.Info("Samples zip location: %s", zipPath)

			// 15. Save state
			ui.Step(14, totalSteps, "Saving state...")
			if err := state.CompletePhase("recon"); err != nil {
				return fmt.Errorf("complete phase: %w", err)
			}
			if err := state.Save(ws.StatePath()); err != nil {
				return fmt.Errorf("save state: %w", err)
			}

			ui.Banner("RECON COMPLETE")
			ui.Info("Next step: download firmware from dustbuilder, then run:")
			ui.Info("  dreame-root flash <path-to-dustbuilder-zip>")

			return nil
		},
	}
}

func verifySampleSize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("verify sample %s: %w", path, err)
	}
	const minSize = 380 * 1024 * 1024 // 380 MB
	const maxSize = 420 * 1024 * 1024 // 420 MB
	if info.Size() < minSize || info.Size() > maxSize {
		return fmt.Errorf("sample %s has unexpected size: %d bytes (expected 380-420 MB)", path, info.Size())
	}
	ui.Info("  Size: %d MB ✓", info.Size()/(1024*1024))
	return nil
}
