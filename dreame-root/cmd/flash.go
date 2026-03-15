package cmd

import (
	"archive/zip"
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/safety"
	"dreame-root/internal/ui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

// expectedFlashFiles are the files that must be present in the dustbuilder zip.
var expectedFlashFiles = []string{
	"check.txt", "toc1.img", "boot.img", "rootfs.img", "fsbl.bin", "payload.bin",
}

// NewFlashCmd creates the "flash" subcommand.
func NewFlashCmd(deps func() (*workspace.Workspace, *logger.Logger, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "flash <zip-path>",
		Short: "Flash rooted firmware (DANGER: can brick device if interrupted)",
		Long:  "Phase 2: Unpack dustbuilder firmware, enter FEL mode, flash via fastboot with safety gates.",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ws, _, _ := deps()
			ctx := context.Background()
			zipPath := args[0]
			totalSteps := 12

			// 1. Load and verify state
			state, err := workspace.LoadState(ws.StatePath())
			if err != nil {
				return fmt.Errorf("load state: %w", err)
			}
			if !state.IsPhaseComplete("recon") {
				return fmt.Errorf("recon phase not complete. Run 'dreame-root recon' first")
			}

			log := mustInitLogger(ws)
			runner := exec.NewRunner(log)
			fel := exec.NewFEL(runner)

			ui.Banner("PHASE 2: FLASH (DANGER ZONE)")

			// 2. Verify and unpack zip
			ui.Step(1, totalSteps, "Unpacking dustbuilder firmware zip...")
			if _, err := os.Stat(zipPath); err != nil {
				return fmt.Errorf("zip file not found: %s", zipPath)
			}
			if err := unpackZip(zipPath, ws.DustbuilderDir()); err != nil {
				return fmt.Errorf("unpack zip: %w", err)
			}

			// 3. Verify all expected files
			ui.Step(2, totalSteps, "Verifying firmware files...")
			for _, f := range expectedFlashFiles {
				p := ws.Path("dustbuilder", f)
				if _, err := os.Stat(p); err != nil {
					return fmt.Errorf("missing required file: %s (is this the correct dustbuilder zip?)", f)
				}
			}
			ui.Success("All firmware files present")

			// 4. Read check.txt
			ui.Step(3, totalSteps, "Reading check value...")
			checkData, err := os.ReadFile(ws.Path("dustbuilder", "check.txt"))
			if err != nil {
				return fmt.Errorf("read check.txt: %w", err)
			}
			checkValue := strings.TrimSpace(string(checkData))
			state.Files.CheckValue = checkValue

			// 5. Display values
			ui.Step(4, totalSteps, "Verifying config and check values...")
			fmt.Printf("  Config value (from recon): %s\n", state.ConfigValue)
			fmt.Printf("  Check value (from zip):    %s\n", checkValue)
			fmt.Println()

			// 6. Command preview
			ui.Header("FLASH COMMAND PREVIEW")
			fmt.Printf(`  The following commands will be executed:

  1. sunxi-fel write 0x28000 dustbuilder/fsbl.bin
  2. sunxi-fel exe 0x28000
  3. [wait 5s]
  4. sunxi-fel write 0x4a000000 dustbuilder/payload.bin
  5. sunxi-fel exe 0x4a000000
  6. fastboot getvar config
  7. fastboot oem dust %s
  8. fastboot oem prep
  9. fastboot flash toc1 toc1.img
  10. fastboot flash boot1 boot.img
  11. fastboot flash rootfs1 rootfs.img
  12. fastboot flash boot2 boot.img
  13. fastboot flash rootfs2 rootfs.img
  14. fastboot reboot
`, checkValue)

			// 7. Pre-flight checklist
			ui.Step(5, totalSteps, "Running pre-flight checklist...")
			if err := safety.RunPreflight([]string{
				"Robot is docked in its base station",
				"Robot is charging (LED indicates charging)",
				"USB cable is connected from breakout PCB to this computer",
				"OTG ID Jumper on breakout PCB is NOT set",
				"You have read and understood the full flashing procedure",
			}); err != nil {
				return err
			}

			// 8. Point of no return
			ui.Step(6, totalSteps, "Confirmation required...")
			ui.Warn("After flashing begins, interruption may BRICK the robot.")
			ui.Warn("The hardware watchdog gives ~160 seconds to complete all flash commands.")
			if err := safety.ConfirmDangerous(
				"You are about to flash modified firmware to the Dreame X40 Ultra.\n"+
					"This will defeat secure boot and install Valetudo-compatible firmware.\n"+
					"Interruption after toc1 flash may require professional repair.",
				"FLASH",
			); err != nil {
				return err
			}

			// 9. FEL entry
			ui.Step(7, totalSteps, "Enter FEL mode now")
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

			// 10. FEL verify
			ui.Step(8, totalSteps, "Verifying FEL connection...")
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

			// 11. Boot to fastboot using ZIP's files
			ui.Step(9, totalSteps, "Booting to fastboot via FEL...")
			fb := exec.NewFastboot(runner, ws.DustbuilderDir())
			fsblPath := ws.Path("dustbuilder", "fsbl.bin")
			payloadPath := ws.Path("dustbuilder", "payload.bin")
			if err := fel.BootToFastboot(ctx, fsblPath, payloadPath, fb); err != nil {
				return fmt.Errorf("boot to fastboot: %w", err)
			}
			ui.Success("Fastboot mode active")

			// 12. FLASH SEQUENCE — start watchdog timer
			ui.Step(10, totalSteps, "FLASHING FIRMWARE...")
			timer := ui.NewTimer(160 * time.Second)
			timer.Start()

			flashErr := executeFlashSequence(ctx, fb, checkValue)

			timer.Stop()

			if flashErr != nil {
				ui.Error("FLASH FAILED")
				ui.Error("%v", flashErr)
				ui.Error("")
				ui.Error("DO NOT PANIC. Power off the robot (hold power 15s).")
				ui.Error("The robot may still be recoverable. Re-read the rooting guide.")
				return flashErr
			}

			// Reboot
			ui.Step(11, totalSteps, "Rebooting robot...")
			if err := fb.Reboot(ctx); err != nil {
				ui.Warn("Reboot command failed: %v (robot may reboot on its own)", err)
			}

			// Save state
			ui.Step(12, totalSteps, "Saving state...")
			if err := state.CompletePhase("flash"); err != nil {
				return fmt.Errorf("complete phase: %w", err)
			}
			if err := state.Save(ws.StatePath()); err != nil {
				return fmt.Errorf("save state: %w", err)
			}

			ui.Banner("FLASH COMPLETE — SUCCESS!")
			ui.Success("Firmware has been flashed successfully.")
			ui.Info("The robot should now reboot with Valetudo-compatible firmware.")
			ui.Info("")
			ui.Info("Next step: dreame-root install")

			return nil
		},
	}
}

// executeFlashSequence runs the critical flash commands. Every command is checked.
// On ANY failure, returns immediately with error.
func executeFlashSequence(ctx context.Context, fb *exec.Fastboot, checkValue string) error {
	// Verify communication
	fmt.Println("  → fastboot getvar config")
	configVal, err := fb.GetVar(ctx, "config")
	if err != nil {
		return fmt.Errorf("getvar config: %w", err)
	}
	ui.Info("  Config: %s", configVal)

	// Dust check — HARD ABORT if not OKAY
	fmt.Println("  → fastboot oem dust <check_value>")
	if _, err := fb.RunChecked(ctx, "oem", "dust", checkValue); err != nil {
		return fmt.Errorf("oem dust: %w", err)
	}
	ui.Success("  oem dust: OKAY")

	// Prep — HARD ABORT if not OKAY
	fmt.Println("  → fastboot oem prep")
	if _, err := fb.RunChecked(ctx, "oem", "prep"); err != nil {
		return fmt.Errorf("oem prep: %w", err)
	}
	ui.Success("  oem prep: OKAY")

	// Flash toc1 — HARD ABORT if not OKAY (secure boot defeat)
	fmt.Println("  → fastboot flash toc1 toc1.img")
	if _, err := fb.RunChecked(ctx, "flash", "toc1", "toc1.img"); err != nil {
		return fmt.Errorf("flash toc1: %w", err)
	}
	ui.Success("  flash toc1: OKAY")

	// After toc1, boot/rootfs MUST follow — no early return without error
	fmt.Println("  → fastboot flash boot1 boot.img")
	if _, err := fb.RunChecked(ctx, "flash", "boot1", "boot.img"); err != nil {
		return fmt.Errorf("flash boot1: %w", err)
	}
	ui.Success("  flash boot1: OKAY")

	fmt.Println("  → fastboot flash rootfs1 rootfs.img")
	if _, err := fb.RunChecked(ctx, "flash", "rootfs1", "rootfs.img"); err != nil {
		return fmt.Errorf("flash rootfs1: %w", err)
	}
	ui.Success("  flash rootfs1: OKAY")

	fmt.Println("  → fastboot flash boot2 boot.img")
	if _, err := fb.RunChecked(ctx, "flash", "boot2", "boot.img"); err != nil {
		return fmt.Errorf("flash boot2: %w", err)
	}
	ui.Success("  flash boot2: OKAY")

	fmt.Println("  → fastboot flash rootfs2 rootfs.img")
	if _, err := fb.RunChecked(ctx, "flash", "rootfs2", "rootfs.img"); err != nil {
		return fmt.Errorf("flash rootfs2: %w", err)
	}
	ui.Success("  flash rootfs2: OKAY")

	return nil
}

func unpackZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer r.Close()

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}

		// Extract to flat directory (ignore subdirectories in zip)
		name := filepath.Base(f.Name)
		destPath := filepath.Join(destDir, name)

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("open %s in zip: %w", f.Name, err)
		}

		out, err := os.Create(destPath)
		if err != nil {
			rc.Close()
			return fmt.Errorf("create %s: %w", destPath, err)
		}

		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return fmt.Errorf("extract %s: %w", f.Name, err)
		}

		out.Close()
		rc.Close()
	}

	return nil
}
