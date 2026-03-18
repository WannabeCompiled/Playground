package phases

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/bubbles/v2/spinner"

	"dreame-root/internal/logger"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

const totalInstallSteps = 12

// Install step IDs.
const (
	installStepLoadState = iota + 1
	installStepWifiConnect
	installStepSetupHttpbridge
	installStepStartHttpbridge
	installStepTestConnectivity
	installStepBackupInstructions
	installStepVerifyBackup
	installStepMoveBackup
	installStepValetudoInstructions
	installStepPostInstall
	installStepSaveState
	installStepDone
)

// installPhaseState tracks the current interactive state.
type installPhaseState int

const (
	installStateRunning installPhaseState = iota
	installStateWaitingWifi
	installStateWaitingBackup
	installStateRetryConnectivity
	installStateRetryBackup
	installStateWaitingValetudo
	installStateShowPostInstall
)

// InstallModel is the Bubbletea model for the install phase.
type InstallModel struct {
	ws        *workspace.Workspace
	log       *logger.Logger
	svc       *services.Services
	altScreen bool

	steps   []tui.StepModel
	spinner spinner.Model
	state   *workspace.State
	Err     error
	done    bool

	phaseState    installPhaseState
	prompt        tui.PromptModel
	dangerConfirm tui.DangerConfirmModel

	// httpbridge subprocess
	httpCmd    *exec.Cmd
	httpCancel context.CancelFunc
	wwwDir     string
	uploadsDir string
}

// NewInstallModel creates a new install phase model.
func NewInstallModel(ws *workspace.Workspace, svc *services.Services, altScreen bool) InstallModel {
	labels := []string{
		"Loading state",
		"Connect to robot's Wi-Fi AP",
		"Setting up httpbridge",
		"Starting httpbridge",
		"Testing connectivity to robot",
		"Backup the robot",
		"Verifying backup",
		"Moving backup to workspace",
		"Install Valetudo on the robot",
		"Post-installation checks",
		"Saving state",
		"Done!",
	}

	steps := make([]tui.StepModel, len(labels))
	for i, l := range labels {
		steps[i] = tui.NewStep(i+1, totalInstallSteps, l, svc.Verbose)
	}

	s := spinner.New(spinner.WithSpinner(spinner.Dot))

	return InstallModel{
		ws:        ws,
		log:       svc.Logger,
		svc:       svc,
		altScreen: altScreen,
		steps:     steps,
		spinner:   s,
	}
}

func (m InstallModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.runStep(installStepLoadState), m.listenForCmd())
}

func (m InstallModel) listenForCmd() tea.Cmd {
	if m.svc.CmdCh == nil {
		return nil
	}
	return func() tea.Msg {
		return tui.CmdNotifyMsg{Cmd: <-m.svc.CmdCh}
	}
}

func (m InstallModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			m.cleanup()
			return m, tea.Quit
		}

		switch m.phaseState {
		case installStateWaitingWifi, installStateWaitingBackup,
			installStateWaitingValetudo, installStateShowPostInstall:
			var cmd tea.Cmd
			m.prompt, cmd = m.prompt.Update(msg)
			return m, cmd

		case installStateRetryConnectivity:
			var cmd tea.Cmd
			m.prompt, cmd = m.prompt.Update(msg)
			return m, cmd

		case installStateRetryBackup:
			var cmd tea.Cmd
			m.dangerConfirm, cmd = m.dangerConfirm.Update(msg)
			return m, cmd
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		for i := range m.steps {
			if m.steps[i].State == tui.StepRunning {
				m.steps[i].Spinner = m.spinner
			}
		}
		return m, cmd

	case tui.CmdNotifyMsg:
		for i := range m.steps {
			if m.steps[i].State == tui.StepRunning {
				m.steps[i].AppendCmd(msg.Cmd)
			}
		}
		return m, m.listenForCmd()

	case tui.PromptResultMsg:
		switch m.phaseState {
		case installStateWaitingWifi:
			m.steps[installStepWifiConnect-1].State = tui.StepSuccess
			m.phaseState = installStateRunning
			return m, m.runStep(installStepSetupHttpbridge)

		case installStateRetryConnectivity:
			if msg.Confirmed {
				m.phaseState = installStateRunning
				// Continue anyway
				m.steps[installStepTestConnectivity-1].State = tui.StepSuccess
				// Show backup instructions
				m.steps[installStepBackupInstructions-1].State = tui.StepRunning
				m.phaseState = installStateWaitingBackup
				m.prompt = tui.NewContinuePrompt("Press Enter when backup upload is complete...")
				return m, nil
			}
			m.cleanup()
			m.Err = fmt.Errorf("connectivity check failed")
			m.done = true
			return m, tea.Quit

		case installStateWaitingBackup:
			m.steps[installStepBackupInstructions-1].State = tui.StepSuccess
			m.phaseState = installStateRunning
			return m, m.runStep(installStepVerifyBackup)

		case installStateRetryBackup:
			if msg.Confirmed {
				m.phaseState = installStateRunning
				m.steps[installStepVerifyBackup-1].State = tui.StepSuccess
				// Skip move — no backup to move
				m.steps[installStepMoveBackup-1].State = tui.StepSuccess
				m.steps[installStepValetudoInstructions-1].State = tui.StepRunning
				m.phaseState = installStateWaitingValetudo
				m.prompt = tui.NewContinuePrompt("Press Enter when Valetudo has been installed and robot is rebooting...")
				return m, nil
			}
			m.cleanup()
			m.Err = fmt.Errorf("backup verification failed — aborted by user")
			m.done = true
			return m, tea.Quit

		case installStateWaitingValetudo:
			m.steps[installStepValetudoInstructions-1].State = tui.StepSuccess
			m.phaseState = installStateRunning
			// Show post-install
			m.steps[installStepPostInstall-1].State = tui.StepRunning
			m.phaseState = installStateShowPostInstall
			m.prompt = tui.NewContinuePrompt("Press Enter to continue...")
			return m, nil

		case installStateShowPostInstall:
			m.steps[installStepPostInstall-1].State = tui.StepSuccess
			m.phaseState = installStateRunning
			m.cleanup()
			return m, m.runStep(installStepSaveState)
		}

	case installConnectivityMsg:
		if msg.err != nil {
			m.phaseState = installStateRetryConnectivity
			m.prompt = tui.NewYesNoPrompt(fmt.Sprintf("Could not connect to 192.168.5.1:22: %v. Continue anyway?", msg.err))
			return m, nil
		}
		m.steps[installStepTestConnectivity-1].State = tui.StepSuccess
		// Show backup instructions
		m.steps[installStepBackupInstructions-1].State = tui.StepRunning
		m.phaseState = installStateWaitingBackup
		m.prompt = tui.NewContinuePrompt("Press Enter when backup upload is complete...")
		return m, nil

	case installBackupVerifyMsg:
		if msg.err != nil {
			m.phaseState = installStateRetryBackup
			m.dangerConfirm = tui.NewDangerConfirm(
				"BACKUP NOT FOUND OR EMPTY\n\n"+
					"Without a backup, you cannot restore the robot's original configuration\n"+
					"(Wi-Fi credentials, device ID, cloud tokens) if something goes wrong.\n"+
					"This is strongly discouraged.",
				"SKIP",
			)
			return m, m.dangerConfirm.Init()
		}
		m.steps[installStepVerifyBackup-1].State = tui.StepSuccess
		return m, m.runStep(installStepMoveBackup)

	case installHttpbridgeSetupMsg:
		m.wwwDir = msg.wwwDir
		m.uploadsDir = msg.uploadsDir
		m.steps[installStepSetupHttpbridge-1].State = tui.StepSuccess
		return m, m.runStep(installStepStartHttpbridge)

	case installHttpbridgeStartedMsg:
		m.httpCmd = msg.cmd
		m.httpCancel = msg.cancel
		m.steps[installStepStartHttpbridge-1].State = tui.StepSuccess
		return m, m.runStep(installStepTestConnectivity)

	case tui.StepCompleteMsg:
		idx := msg.StepID - 1
		if msg.Err != nil {
			m.steps[idx].State = tui.StepFailed
			m.steps[idx].Error = msg.Err.Error()
			m.Err = msg.Err
			m.cleanup()
			m.done = true
			return m, tea.Quit
		}

		m.steps[idx].State = tui.StepSuccess

		switch msg.StepID {
		case installStepLoadState:
			if state, ok := msg.Result.(*workspace.State); ok {
				m.state = state
			}
			// Show Wi-Fi instructions
			m.steps[installStepWifiConnect-1].State = tui.StepRunning
			m.phaseState = installStateWaitingWifi
			m.prompt = tui.NewContinuePrompt("Press Enter when connected to robot's Wi-Fi...")
			return m, nil

		case installStepStartHttpbridge:
			return m, m.runStep(installStepTestConnectivity)

		case installStepTestConnectivity:
			// Handled via installConnectivityMsg
			return m, nil

		case installStepMoveBackup:
			// Show Valetudo install instructions
			m.steps[installStepValetudoInstructions-1].State = tui.StepRunning
			m.phaseState = installStateWaitingValetudo
			m.prompt = tui.NewContinuePrompt("Press Enter when Valetudo has been installed and robot is rebooting...")
			return m, nil

		case installStepSaveState:
			m.steps[installStepDone-1].State = tui.StepSuccess
			m.done = true
			return m, tea.Quit

		default:
			nextStep := msg.StepID + 1
			if nextStep > totalInstallSteps {
				m.done = true
				return m, tea.Quit
			}
			return m, m.runStep(nextStep)
		}
	}

	return m, nil
}

func (m InstallModel) View() tea.View {
	var b strings.Builder

	b.WriteString("\n")
	banner := "PHASE 3: INSTALL VALETUDO"
	if m.svc.DryRun {
		banner += " [DRY RUN]"
	}
	b.WriteString(tui.StyleBanner.Render(banner))
	b.WriteString("\n\n")

	for i := range m.steps {
		b.WriteString(m.steps[i].View())
		b.WriteString("\n")
	}

	// Wi-Fi connection instructions
	if m.phaseState == installStateWaitingWifi {
		b.WriteString("\n")
		instructions := tui.NewInstructions("CONNECT TO ROBOT WI-FI", `  1. Open your laptop's Wi-Fi settings
  2. Connect to the robot's Wi-Fi AP (usually named "dreame-XXXX" or similar)
  3. On Android: disable mobile data first
  4. Wait for connection to establish`)
		b.WriteString(instructions.View())
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Connectivity retry
	if m.phaseState == installStateRetryConnectivity {
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Backup instructions
	if m.phaseState == installStateWaitingBackup {
		b.WriteString("\n")
		instructions := tui.NewInstructions("BACKUP INSTRUCTIONS", `  SSH into the robot and create a backup. The SSH key came from dustbuilder.

  In a separate terminal, run:
    ssh -i ./your/keyfile root@192.168.5.1

  Then ON THE ROBOT, run:
    tar cvf /tmp/backup.tar /mnt/private/ /mnt/misc/
    curl -X POST http://192.168.5.101:1337/upload -F 'file=@/tmp/backup.tar'`)
		b.WriteString(instructions.View())
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Backup retry (requires typed confirmation)
	if m.phaseState == installStateRetryBackup {
		b.WriteString("\n")
		b.WriteString(m.dangerConfirm.View())
		b.WriteString("\n")
	}

	// Valetudo install instructions
	if m.phaseState == installStateWaitingValetudo {
		b.WriteString("\n")
		instructions := tui.NewInstructions("VALETUDO INSTALLATION", `  ON THE ROBOT via SSH, run these commands:

    wget http://192.168.5.101:1337/valetudo -O /tmp/valetudo
    mv /tmp/valetudo /data/valetudo
    chmod +x /data/valetudo
    cp /misc/_root_postboot.sh.tpl /data/_root_postboot.sh
    chmod +x /data/_root_postboot.sh
    reboot`)
		b.WriteString(instructions.View())
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Post-install known issues
	if m.phaseState == installStateShowPostInstall {
		b.WriteString("\n")
		b.WriteString(tui.StyleBold.Render("KNOWN ISSUES TO CHECK") + "\n\n")
		b.WriteString(tui.StyleInstructionBox.Render(
			tui.StyleWarn.Render("NEGATIVE DEVICE ID")+"\n"+
				"Robots manufactured ~Aug 2025+ have negative deviceIds that\n"+
				"break miio auto-detection. Check on the robot:\n\n"+
				"  cat /mnt/private/ULI/factory/did.txt\n\n"+
				"If negative, fix with:\n"+
				"  mount -o remount,rw /mnt/private\n"+
				"  cp /mnt/private/ULI/factory/did.txt \\\n"+
				"     /mnt/private/ULI/factory/did_orig.txt && sync\n"+
				"  nano /mnt/private/ULI/factory/did.txt  # make positive\n"+
				"  rm /data/config/miio/device.conf\n"+
				"  reboot") + "\n\n")
		b.WriteString(tui.StyleInstructionBox.Render(
			tui.StyleWarn.Render("WI-FI CONNECTIVITY")+"\n"+
				"If the robot won't stay connected to home Wi-Fi, run:\n\n"+
				"  rm -f /data/config/miio/wifi.conf \\\n"+
				"       /data/config/wifi/wpa_supplicant.conf \\\n"+
				"       /var/run/wpa_supplicant.conf\n"+
				"  dreame_release.na -c 9 -i ap_info -m \" \"\n"+
				"  reboot\n\n"+
				"Then reconfigure Wi-Fi via Valetudo web UI.") + "\n\n")
		b.WriteString(tui.StyleInfo.Render("Consider running post-root-diagnostic.sh on the robot for a full check.") + "\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Done
	if m.done && m.Err == nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleBanner.Render("VALETUDO INSTALLATION COMPLETE!"))
		b.WriteString("\n\n")
		b.WriteString(tui.StyleSuccess.Render(tui.IconCheck+" Your Dreame X40 Ultra is now running Valetudo!") + "\n\n")
		b.WriteString(tui.StyleInfo.Render("Next steps:") + "\n")
		b.WriteString(tui.StyleInfo.Render("  1. Connect to the robot's Wi-Fi AP") + "\n")
		b.WriteString(tui.StyleInfo.Render("  2. Open http://192.168.5.1 in your browser") + "\n")
		b.WriteString(tui.StyleInfo.Render("  3. Configure your home Wi-Fi in the Valetudo web UI") + "\n")
		b.WriteString(tui.StyleInfo.Render("  4. Read the getting started guide:") + "\n")
		b.WriteString(tui.StyleInfo.Render("     https://valetudo.cloud/pages/general/getting-started.html") + "\n")
	}

	if m.Err != nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render("Error: "+m.Err.Error()) + "\n")
	}

	return tea.View{Content: b.String(), AltScreen: m.altScreen && !m.done}
}

func (m *InstallModel) cleanup() {
	if m.httpCmd != nil && m.httpCmd.Process != nil {
		m.httpCmd.Process.Kill()
		m.httpCmd.Wait()
	}
	if m.httpCancel != nil {
		m.httpCancel()
	}
}

func (m InstallModel) runStep(stepID int) tea.Cmd {
	idx := stepID - 1
	m.steps[idx].State = tui.StepRunning

	switch stepID {
	case installStepLoadState:
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			state, err := workspace.LoadState(statePath)
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("load state: %w", err)}
			}
			if !state.IsPhaseComplete("flash") {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("flash phase not complete. Run 'dreame-root flash' first")}
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: state}
		}

	case installStepSetupHttpbridge:
		valetudoSrc := m.ws.Path("valetudo", "valetudo")
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			wwwDir := filepath.Join(os.TempDir(), "dreame-httpbridge-www")
			uploadsDir := filepath.Join(wwwDir, "uploads")
			if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("create www dir: %w", err)}
			}

			if !isDryRun {
				// Copy valetudo binary to www/
				valetudoDst := filepath.Join(wwwDir, "valetudo")
				srcData, err := os.ReadFile(valetudoSrc)
				if err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("read valetudo binary: %w", err)}
				}
				if err := os.WriteFile(valetudoDst, srcData, 0o755); err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("copy valetudo to www: %w", err)}
				}
			}

			return installHttpbridgeSetupMsg{wwwDir: wwwDir, uploadsDir: uploadsDir}
		}

	case installStepStartHttpbridge:
		httpbridgePath := m.ws.Path("valetudo", "valetudo-helper-httpbridge")
		wwwDir := m.wwwDir
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// In dry-run, skip actually starting httpbridge
				return installHttpbridgeStartedMsg{cmd: nil, cancel: func() {}}
			}
			ctx, cancel := context.WithCancel(context.Background())
			httpCmd := exec.CommandContext(ctx, httpbridgePath)
			httpCmd.Dir = wwwDir

			if err := httpCmd.Start(); err != nil {
				cancel()
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("start httpbridge: %w", err)}
			}

			time.Sleep(2 * time.Second)
			return installHttpbridgeStartedMsg{cmd: httpCmd, cancel: cancel}
		}

	case installStepTestConnectivity:
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				return installConnectivityMsg{}
			}
			conn, err := net.DialTimeout("tcp", "192.168.5.1:22", 5*time.Second)
			if err != nil {
				return installConnectivityMsg{err: err}
			}
			conn.Close()
			return installConnectivityMsg{}
		}

	case installStepVerifyBackup:
		uploadsDir := m.uploadsDir
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				return installBackupVerifyMsg{}
			}
			backupSrc := filepath.Join(uploadsDir, "backup.tar")
			info, err := os.Stat(backupSrc)
			if err != nil || info.Size() == 0 {
				return installBackupVerifyMsg{err: fmt.Errorf("backup not found or empty")}
			}
			return installBackupVerifyMsg{}
		}

	case installStepMoveBackup:
		uploadsDir := m.uploadsDir
		state := m.state
		backupDst := m.ws.Path("backups", "backup.tar")
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// No real backup exists in dry-run
				return tui.StepCompleteMsg{StepID: stepID}
			}
			backupSrc := filepath.Join(uploadsDir, "backup.tar")
			data, err := os.ReadFile(backupSrc)
			if err != nil {
				// Non-fatal
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := os.WriteFile(backupDst, data, 0o644); err != nil {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if state != nil {
				fi, err := workspace.ComputeFileInfo(backupDst, "backups/backup.tar")
				if err == nil {
					state.Files.BackupTar = fi
				}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case installStepSaveState:
		state := m.state
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			if state == nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("no state loaded")}
			}
			if err := state.CompletePhase("install"); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("complete phase: %w", err)}
			}
			if err := state.Save(statePath); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("save state: %w", err)}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}
	}

	return nil
}

// Internal messages for install phase.
type installHttpbridgeSetupMsg struct {
	wwwDir     string
	uploadsDir string
}

type installHttpbridgeStartedMsg struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
}

type installConnectivityMsg struct {
	err error
}

type installBackupVerifyMsg struct {
	err error
}
