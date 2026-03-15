package cmd

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"dreame-root/internal/logger"
	"dreame-root/internal/ui"
	"dreame-root/internal/workspace"

	"github.com/spf13/cobra"
)

// NewInstallCmd creates the "install" subcommand.
func NewInstallCmd(deps func() (*workspace.Workspace, *logger.Logger, bool)) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Guide Valetudo installation on the rooted robot",
		Long:  "Phase 3: Start httpbridge, guide SSH backup, install Valetudo, check for known issues.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ws, _, _ := deps()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			totalSteps := 12

			// 1. Load and verify state
			state, err := workspace.LoadState(ws.StatePath())
			if err != nil {
				return fmt.Errorf("load state: %w", err)
			}
			if !state.IsPhaseComplete("flash") {
				return fmt.Errorf("flash phase not complete. Run 'dreame-root flash' first")
			}

			ui.Banner("PHASE 3: INSTALL VALETUDO")

			// 2. Connect to robot Wi-Fi
			ui.Step(1, totalSteps, "Connect to robot's Wi-Fi AP")
			fmt.Println(`
  The robot should now be broadcasting a Wi-Fi access point.

  1. Open your laptop's Wi-Fi settings
  2. Connect to the robot's Wi-Fi AP (usually named "dreame-XXXX" or similar)
  3. On Android: disable mobile data first
  4. Wait for connection to establish`)
			fmt.Println()
			fmt.Print("Press Enter when connected to robot's Wi-Fi...")
			bufio.NewReader(os.Stdin).ReadString('\n')

			// 3. Prepare httpbridge www directory
			ui.Step(2, totalSteps, "Setting up httpbridge...")
			wwwDir := filepath.Join(os.TempDir(), "dreame-httpbridge-www")
			uploadsDir := filepath.Join(wwwDir, "uploads")
			if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
				return fmt.Errorf("create www dir: %w", err)
			}

			// Copy valetudo binary to www/
			valetudoSrc := ws.Path("valetudo", "valetudo")
			valetudoDst := filepath.Join(wwwDir, "valetudo")
			srcData, err := os.ReadFile(valetudoSrc)
			if err != nil {
				return fmt.Errorf("read valetudo binary: %w", err)
			}
			if err := os.WriteFile(valetudoDst, srcData, 0o755); err != nil {
				return fmt.Errorf("copy valetudo to www: %w", err)
			}

			// 4. Start httpbridge
			ui.Step(3, totalSteps, "Starting httpbridge...")
			httpbridgePath := ws.Path("valetudo", "valetudo-helper-httpbridge")
			httpCmd := exec.CommandContext(ctx, httpbridgePath)
			httpCmd.Dir = wwwDir
			httpCmd.Stdout = os.Stdout
			httpCmd.Stderr = os.Stderr

			if err := httpCmd.Start(); err != nil {
				return fmt.Errorf("start httpbridge: %w", err)
			}

			// Register cleanup
			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
			go func() {
				<-sigCh
				if httpCmd.Process != nil {
					httpCmd.Process.Kill()
				}
				cancel()
			}()
			defer func() {
				if httpCmd.Process != nil {
					httpCmd.Process.Kill()
					httpCmd.Wait()
				}
			}()

			// Give httpbridge a moment to start
			time.Sleep(2 * time.Second)
			ui.Success("httpbridge started (serving from %s)", wwwDir)

			// 5. Test connectivity
			ui.Step(4, totalSteps, "Testing connectivity to robot...")
			conn, err := net.DialTimeout("tcp", "192.168.5.1:22", 5*time.Second)
			if err != nil {
				ui.Warn("Could not connect to 192.168.5.1:22: %v", err)
				ui.Warn("Make sure you're connected to the robot's Wi-Fi AP")
				fmt.Print("Continue anyway? (y/n): ")
				input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if input[0] != 'y' && input[0] != 'Y' {
					return fmt.Errorf("connectivity check failed")
				}
			} else {
				conn.Close()
				ui.Success("Robot is reachable at 192.168.5.1:22")
			}

			// 6. SSH and backup instructions
			ui.Step(5, totalSteps, "Backup the robot")
			ui.Header("BACKUP INSTRUCTIONS")
			fmt.Println(`  SSH into the robot and create a backup. The SSH key came from dustbuilder.

  In a separate terminal, run:
    ssh -i ./your/keyfile root@192.168.5.1

  Then ON THE ROBOT, run:
    tar cvf /tmp/backup.tar /mnt/private/ /mnt/misc/
    curl -X POST http://192.168.5.101:1337/upload -F 'file=@/tmp/backup.tar'`)
			fmt.Println()
			fmt.Print("Press Enter when backup upload is complete...")
			bufio.NewReader(os.Stdin).ReadString('\n')

			// 7. Verify backup
			ui.Step(6, totalSteps, "Verifying backup...")
			backupSrc := filepath.Join(uploadsDir, "backup.tar")
			backupInfo, err := os.Stat(backupSrc)
			if err != nil || backupInfo.Size() == 0 {
				ui.Warn("Backup file not found or empty at %s", backupSrc)
				fmt.Print("Continue without verified backup? (y/n): ")
				input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if input[0] != 'y' && input[0] != 'Y' {
					return fmt.Errorf("backup verification failed")
				}
			} else {
				ui.Success("Backup found: %s (%d MB)", backupSrc, backupInfo.Size()/(1024*1024))
			}

			// 8. Move backup to workspace
			ui.Step(7, totalSteps, "Moving backup to workspace...")
			backupDst := ws.Path("backups", "backup.tar")
			if backupData, err := os.ReadFile(backupSrc); err == nil {
				if err := os.WriteFile(backupDst, backupData, 0o644); err != nil {
					ui.Warn("Could not copy backup: %v", err)
				} else {
					state.Files.BackupTar.Path = "backups/backup.tar"
					state.Files.BackupTar.Size = int64(len(backupData))
					ui.Success("Backup saved to %s", backupDst)
				}
			}

			// 9. Valetudo install instructions
			ui.Step(8, totalSteps, "Install Valetudo on the robot")
			ui.Header("VALETUDO INSTALLATION")
			fmt.Println(`  ON THE ROBOT via SSH, run these commands:

    wget http://192.168.5.101:1337/valetudo -O /tmp/valetudo
    mv /tmp/valetudo /data/valetudo
    chmod +x /data/valetudo
    cp /misc/_root_postboot.sh.tpl /data/_root_postboot.sh
    chmod +x /data/_root_postboot.sh
    reboot`)
			fmt.Println()
			fmt.Print("Press Enter when Valetudo has been installed and robot is rebooting...")
			bufio.NewReader(os.Stdin).ReadString('\n')

			// 10. Post-install checks
			ui.Step(9, totalSteps, "Post-installation checks")
			ui.Header("KNOWN ISSUES TO CHECK")

			fmt.Println(`  ┌─ NEGATIVE DEVICE ID ─────────────────────────────────────────┐
  │ Robots manufactured ~Aug 2025+ have negative deviceIds that │
  │ break miio auto-detection. Check on the robot:              │
  │                                                             │
  │   cat /mnt/private/ULI/factory/did.txt                      │
  │                                                             │
  │ If negative, fix with:                                      │
  │   mount -o remount,rw /mnt/private                          │
  │   cp /mnt/private/ULI/factory/did.txt \                      │
  │      /mnt/private/ULI/factory/did_orig.txt && sync          │
  │   nano /mnt/private/ULI/factory/did.txt  # make positive    │
  │   rm /data/config/miio/device.conf                          │
  │   reboot                                                    │
  └─────────────────────────────────────────────────────────────┘`)
			fmt.Println()
			fmt.Println(`  ┌─ WI-FI CONNECTIVITY ────────────────────────────────────────┐
  │ If the robot won't stay connected to home Wi-Fi, run:       │
  │                                                             │
  │   rm -f /data/config/miio/wifi.conf \                        │
  │        /data/config/wifi/wpa_supplicant.conf \               │
  │        /var/run/wpa_supplicant.conf                         │
  │   dreame_release.na -c 9 -i ap_info -m " "                 │
  │   reboot                                                    │
  │                                                             │
  │ Then reconfigure Wi-Fi via Valetudo web UI.                 │
  └─────────────────────────────────────────────────────────────┘`)
			fmt.Println()

			ui.Info("Consider running post-root-diagnostic.sh on the robot for a full check.")

			// 11. Save state
			ui.Step(10, totalSteps, "Saving state...")
			if err := state.CompletePhase("install"); err != nil {
				return fmt.Errorf("complete phase: %w", err)
			}
			if err := state.Save(ws.StatePath()); err != nil {
				return fmt.Errorf("save state: %w", err)
			}

			// 12. Done!
			ui.Banner("VALETUDO INSTALLATION COMPLETE!")
			ui.Success("Your Dreame X40 Ultra is now running Valetudo!")
			fmt.Println()
			ui.Info("Next steps:")
			ui.Info("  1. Connect to the robot's Wi-Fi AP")
			ui.Info("  2. Open http://192.168.5.1 in your browser")
			ui.Info("  3. Configure your home Wi-Fi in the Valetudo web UI")
			ui.Info("  4. Read the getting started guide:")
			ui.Info("     https://valetudo.cloud/pages/general/getting-started.html")

			return nil
		},
	}
}
