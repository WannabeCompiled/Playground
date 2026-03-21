package phases

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/bubbles/v2/spinner"

	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

const totalFlashSteps = 12

// Flash step IDs.
const (
	flashStepLoadState = iota + 1
	flashStepUnpackZip
	flashStepVerifyFiles
	flashStepReadCheck
	flashStepPreflight
	flashStepConfirm
	flashStepFELInstructions
	flashStepVerifyFEL
	flashStepBootFastboot
	flashStepFlashSequence
	flashStepReboot
	flashStepSaveState
)

// flashPhaseState tracks the current interactive state.
type flashPhaseState int

const (
	flashStateRunning flashPhaseState = iota
	flashStatePreflight
	flashStateDangerConfirm
	flashStateWaitingFEL
	flashStateRetryFEL
	flashStateFlashing // critical — ctrl+C blocked
)

// Flash sub-command definition
type flashCmd struct {
	Label string
	Args  []string
}

// FlashModel is the Bubbletea model for the flash phase.
type FlashModel struct {
	ws        *workspace.Workspace
	log       *logger.Logger
	svc       *services.Services
	altScreen bool
	zipPath   string

	steps   []tui.StepModel
	spinner spinner.Model
	state   *workspace.State
	Err     error
	done    bool

	phaseState    flashPhaseState
	prompt        tui.PromptModel
	preflight     tui.PreflightModel
	dangerConfirm tui.DangerConfirmModel
	felError      string

	// Flash sequence state
	checkValue    string
	configVal     string
	countdown     tui.CountdownModel
	flashCmds     []flashCmd
	flashStep     int
	flashDone     []bool // which sub-commands completed
	flashErr      error
	toc1Completed bool // true after toc1 flash succeeds — past point of no return
	ctrlcWarn     bool // show ctrl+c warning briefly
	sigBlocked    chan os.Signal // non-nil while signals are blocked during flash
}

// expectedFlashFiles are the files that must be present in the dustbuilder zip.
var expectedFlashFiles = []string{
	"check.txt", "toc1.img", "boot.img", "rootfs.img", "fsbl.bin", "payload.bin",
}

// NewFlashModel creates a new flash phase model.
func NewFlashModel(ws *workspace.Workspace, svc *services.Services, altScreen bool, zipPath string) FlashModel {
	labels := []string{
		"Loading state",
		"Unpacking dustbuilder firmware zip",
		"Verifying firmware files",
		"Reading check value",
		"Running pre-flight checklist",
		"Confirmation required",
		"Enter FEL mode",
		"Verifying FEL connection",
		"Booting to fastboot via FEL",
		"FLASHING FIRMWARE",
		"Rebooting robot",
		"Saving state",
	}

	steps := make([]tui.StepModel, len(labels))
	for i, l := range labels {
		steps[i] = tui.NewStep(i+1, totalFlashSteps, l, svc.Verbose)
	}

	s := spinner.New(spinner.WithSpinner(spinner.Dot))

	return FlashModel{
		ws:        ws,
		log:       svc.Logger,
		svc:       svc,
		altScreen: altScreen,
		zipPath:   zipPath,
		steps:     steps,
		spinner:   s,
		countdown: tui.NewCountdown(160 * time.Second),
	}
}

func (m FlashModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.runStep(flashStepLoadState), m.listenForCmd())
}

func (m FlashModel) listenForCmd() tea.Cmd {
	if m.svc.CmdCh == nil {
		return nil
	}
	return func() tea.Msg {
		return tui.CmdNotifyMsg{Cmd: <-m.svc.CmdCh}
	}
}

func (m FlashModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		// Block ctrl+c during flashing
		if m.phaseState == flashStateFlashing {
			if msg.String() == "ctrl+c" || msg.String() == "q" {
				m.ctrlcWarn = true
				return m, nil
			}
		}

		if msg.String() == "ctrl+c" || msg.String() == "q" {
			return m, tea.Quit
		}

		switch m.phaseState {
		case flashStatePreflight:
			var cmd tea.Cmd
			m.preflight, cmd = m.preflight.Update(msg)
			return m, cmd

		case flashStateDangerConfirm:
			var cmd tea.Cmd
			m.dangerConfirm, cmd = m.dangerConfirm.Update(msg)
			return m, cmd

		case flashStateWaitingFEL:
			var cmd tea.Cmd
			m.prompt, cmd = m.prompt.Update(msg)
			return m, cmd

		case flashStateRetryFEL:
			var cmd tea.Cmd
			m.prompt, cmd = m.prompt.Update(msg)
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

	case tui.CountdownTickMsg:
		var cmd tea.Cmd
		m.countdown, cmd = m.countdown.Update(msg)
		return m, cmd

	case tui.PreflightResultMsg:
		m.steps[flashStepPreflight-1].State = tui.StepSuccess
		if !msg.Passed {
			m.steps[flashStepPreflight-1].State = tui.StepFailed
			m.steps[flashStepPreflight-1].Error = "Failed: " + msg.Failed
			m.Err = fmt.Errorf("pre-flight check failed: %s", msg.Failed)
			m.done = true
			return m, tea.Quit
		}
		// Move to danger confirm
		m.steps[flashStepConfirm-1].State = tui.StepRunning
		m.phaseState = flashStateDangerConfirm
		m.dangerConfirm = tui.NewDangerConfirm(
			"You are about to flash modified firmware to the Dreame X40 Ultra.\n"+
				"This will defeat secure boot and install Valetudo-compatible firmware.\n"+
				"Interruption after toc1 flash may require professional repair.\n\n"+
				"The hardware watchdog gives ~160 seconds to complete all flash commands.",
			"FLASH",
		)
		return m, m.dangerConfirm.Init()

	case tui.PromptResultMsg:
		switch m.phaseState {
		case flashStateDangerConfirm:
			m.steps[flashStepConfirm-1].State = tui.StepSuccess
			if !msg.Confirmed {
				m.steps[flashStepConfirm-1].State = tui.StepFailed
				m.steps[flashStepConfirm-1].Error = "Aborted by user"
				m.Err = fmt.Errorf("flash aborted by user")
				m.done = true
				return m, tea.Quit
			}
			// Show FEL instructions
			m.steps[flashStepFELInstructions-1].State = tui.StepRunning
			m.phaseState = flashStateWaitingFEL
			m.prompt = tui.NewContinuePrompt("Press Enter when ready...")
			return m, nil

		case flashStateWaitingFEL:
			m.steps[flashStepFELInstructions-1].State = tui.StepSuccess
			m.phaseState = flashStateRunning
			return m, m.runStep(flashStepVerifyFEL)

		case flashStateRetryFEL:
			if msg.Confirmed {
				m.felError = ""
				m.phaseState = flashStateRunning
				return m, m.runStep(flashStepVerifyFEL)
			}
			m.steps[flashStepVerifyFEL-1].State = tui.StepFailed
			m.steps[flashStepVerifyFEL-1].Error = "FEL verification aborted by user"
			m.Err = fmt.Errorf("FEL verification aborted by user")
			m.done = true
			return m, tea.Quit
		}

	case flashFELFailedMsg:
		m.felError = msg.err.Error()
		m.phaseState = flashStateRetryFEL
		m.prompt = tui.NewYesNoPrompt("Retry FEL verification?")
		return m, nil

	case tui.FlashStepMsg:
		if msg.Err != nil {
			m.flashErr = msg.Err
			m.countdown.Stop()
			m.unblockSignals()
			m.steps[flashStepFlashSequence-1].State = tui.StepFailed
			m.steps[flashStepFlashSequence-1].Error = msg.Err.Error()
			m.Err = msg.Err
			m.done = true
			// DO NOT quit — show recovery info
			return m, nil
		}
		m.flashDone[m.flashStep] = true
		// Track toc1 completion — after toc1, secure boot is defeated and
		// remaining partitions MUST be flashed or the device won't boot.
		if m.flashStep < len(m.flashCmds) && strings.Contains(m.flashCmds[m.flashStep].Label, "toc1") {
			m.toc1Completed = true
		}
		m.flashStep++
		if m.flashStep >= len(m.flashCmds) {
			// All flash commands done!
			m.countdown.Stop()
			m.unblockSignals()
			m.steps[flashStepFlashSequence-1].State = tui.StepSuccess
			m.phaseState = flashStateRunning
			return m, m.runStep(flashStepReboot)
		}
		return m, m.runFlashSubStep()

	case tui.StepCompleteMsg:
		idx := msg.StepID - 1
		if msg.Err != nil {
			m.steps[idx].State = tui.StepFailed
			m.steps[idx].Error = msg.Err.Error()
			m.Err = msg.Err
			m.done = true
			return m, tea.Quit
		}

		m.steps[idx].State = tui.StepSuccess

		switch msg.StepID {
		case flashStepLoadState:
			if state, ok := msg.Result.(*workspace.State); ok {
				m.state = state
			}
			return m, m.runStep(flashStepUnpackZip)

		case flashStepReadCheck:
			if result, ok := msg.Result.(flashCheckResult); ok {
				m.checkValue = result.checkValue
				m.configVal = result.configVal
			}
			// Start preflight
			m.steps[flashStepPreflight-1].State = tui.StepRunning
			m.phaseState = flashStatePreflight
			m.preflight = tui.NewPreflight([]string{
				"Robot is docked in its base station",
				"Robot is charging (LED indicates charging) and battery is not critically low",
				"USB cable is a known-good data cable (short, not charge-only) connected to a USB 2.0 port",
				"USB cable is connected from breakout PCB to this computer (no other fastboot devices attached)",
				"OTG ID Jumper on breakout PCB is NOT set",
				"You have read and understood the full flashing procedure",
			})
			return m, m.preflight.Init()

		case flashStepBootFastboot:
			// Begin flash sequence
			return m, m.beginFlashSequence()

		case flashStepReboot:
			return m, m.runStep(flashStepSaveState)

		case flashStepSaveState:
			m.done = true
			return m, tea.Quit

		default:
			nextStep := msg.StepID + 1
			if nextStep > totalFlashSteps {
				m.done = true
				return m, tea.Quit
			}
			return m, m.runStep(nextStep)
		}
	}

	return m, nil
}

func (m FlashModel) View() tea.View {
	var b strings.Builder

	b.WriteString("\n")
	banner := "PHASE 2: FLASH (DANGER ZONE)"
	if m.svc.DryRun {
		banner += " [DRY RUN]"
	}
	b.WriteString(tui.StyleBanner.Render(banner))
	b.WriteString("\n\n")

	for i := range m.steps {
		b.WriteString(m.steps[i].View())
		b.WriteString("\n")
	}

	// Show config/check values when available
	if m.checkValue != "" && m.configVal != "" {
		b.WriteString("\n")
		b.WriteString(tui.StyleInfo.Render(fmt.Sprintf("  Config value (from recon): %s", m.configVal)) + "\n")
		b.WriteString(tui.StyleInfo.Render(fmt.Sprintf("  Check value (from zip):    %s", m.checkValue)) + "\n")
	}

	// Preflight checklist
	if m.phaseState == flashStatePreflight {
		b.WriteString("\n")
		b.WriteString(m.preflight.View())
		b.WriteString("\n")
	}

	// Danger confirmation
	if m.phaseState == flashStateDangerConfirm {
		b.WriteString("\n")
		b.WriteString(m.dangerConfirm.View())
		b.WriteString("\n")
	}

	// FEL instructions
	if m.phaseState == flashStateWaitingFEL {
		b.WriteString("\n")
		instructions := tui.NewInstructions("PHYSICAL STEPS TO ENTER FEL MODE", felInstructions)
		b.WriteString(instructions.View())
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// FEL retry
	if m.phaseState == flashStateRetryFEL {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render(tui.IconCross+" FEL verification failed: "+m.felError) + "\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Flash sequence progress
	if m.phaseState == flashStateFlashing && m.flashCmds != nil {
		b.WriteString("\n")
		b.WriteString(m.countdown.View())
		b.WriteString("\n\n")

		for i, cmd := range m.flashCmds {
			prefix := fmt.Sprintf("  [%d/%d]", i+1, len(m.flashCmds))
			if i < m.flashStep {
				b.WriteString(tui.StyleSuccess.Render(prefix+" "+cmd.Label+" "+tui.IconCheck) + "\n")
			} else if i == m.flashStep {
				if m.flashErr != nil {
					b.WriteString(tui.StyleError.Render(prefix+" "+cmd.Label+" "+tui.IconCross) + "\n")
				} else {
					b.WriteString(tui.StyleWarn.Render(prefix+" "+cmd.Label+" ⟳ running...") + "\n")
				}
			} else {
				b.WriteString(tui.StyleDim.Render(prefix+" "+cmd.Label) + "\n")
			}
		}

		// Note about expected sparse format warning (shown during boot/rootfs flashing)
		if m.flashStep >= 4 && m.flashErr == nil { // boot1 and beyond
			b.WriteString(tui.StyleDim.Render("\n  Note: \"Invalid sparse file format at header magic\" warnings are NORMAL and safe to ignore.") + "\n")
		}

		if m.ctrlcWarn {
			b.WriteString("\n")
			b.WriteString(tui.StyleError.Render("⚠ CANNOT INTERRUPT — DEVICE WILL BRICK") + "\n")
		}
	}

	// Flash failure recovery info — different advice depending on whether
	// toc1 has been flashed (past point of no return for secure boot).
	if m.flashErr != nil {
		b.WriteString("\n")
		if m.toc1Completed {
			// CRITICAL: After toc1, powering off without completing boot/rootfs
			// flash will leave the device unable to boot (soft-brick).
			recovery := "FLASH FAILED — DO NOT POWER OFF THE ROBOT!\n\n" +
				m.flashErr.Error() + "\n\n" +
				"Secure boot has been defeated (toc1 was flashed).\n" +
				"The remaining partitions MUST be written or the device will not boot.\n\n" +
				"RECOVERY: Stay in fastboot mode and run these commands manually:\n"
			for i := m.flashStep; i < len(m.flashCmds); i++ {
				recovery += "  " + m.flashCmds[i].Label + "\n"
			}
			recovery += "  fastboot reboot\n\n" +
				"If fastboot has disconnected, re-enter FEL mode and try again.\n" +
				"Do NOT power off until all boot/rootfs partitions are written."
			b.WriteString(tui.StyleDangerBox.Render(recovery) + "\n")
		} else {
			// Before toc1: safe to power off and retry from scratch.
			b.WriteString(tui.StyleDangerBox.Render(
				"FLASH FAILED\n\n"+
					m.flashErr.Error()+"\n\n"+
					"This failure occurred BEFORE secure boot was modified.\n"+
					"It is safe to power off the robot (hold power 15s) and retry.\n"+
					"Re-read the flashing instructions before trying again.") + "\n")
		}
		b.WriteString("\n")
		b.WriteString(tui.StyleDim.Render("Press q to exit.") + "\n")
	}

	// Success
	if m.done && m.Err == nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleBanner.Render("FLASH COMPLETE — SUCCESS!"))
		b.WriteString("\n\n")
		b.WriteString(tui.StyleSuccess.Render(tui.IconCheck+" Firmware has been flashed successfully.") + "\n")
		b.WriteString(tui.StyleInfo.Render("The robot should now reboot with Valetudo-compatible firmware.") + "\n")
		b.WriteString(tui.StyleInfo.Render("Next step: dreame-root install") + "\n")
	}

	if m.Err != nil && m.flashErr == nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render("Error: "+m.Err.Error()) + "\n")
	}

	return tea.View{Content: b.String(), AltScreen: m.altScreen && !m.done}
}

func (m *FlashModel) beginFlashSequence() tea.Cmd {
	m.flashCmds = []flashCmd{
		{Label: "fastboot getvar config", Args: []string{"getvar", "config"}},
		{Label: fmt.Sprintf("fastboot oem dust %s", m.checkValue), Args: []string{"oem", "dust", m.checkValue}},
		{Label: "fastboot oem prep", Args: []string{"oem", "prep"}},
		{Label: "fastboot flash toc1 toc1.img", Args: []string{"flash", "toc1", "toc1.img"}},
		{Label: "fastboot flash boot1 boot.img", Args: []string{"flash", "boot1", "boot.img"}},
		{Label: "fastboot flash rootfs1 rootfs.img", Args: []string{"flash", "rootfs1", "rootfs.img"}},
		{Label: "fastboot flash boot2 boot.img", Args: []string{"flash", "boot2", "boot.img"}},
		{Label: "fastboot flash rootfs2 rootfs.img", Args: []string{"flash", "rootfs2", "rootfs.img"}},
	}
	m.flashDone = make([]bool, len(m.flashCmds))
	m.flashStep = 0
	m.phaseState = flashStateFlashing
	m.steps[flashStepFlashSequence-1].State = tui.StepRunning

	// Block SIGINT/SIGTERM during flash to prevent accidental interruption
	// (skip in dry-run mode to avoid interfering with test harnesses)
	if !m.svc.DryRun {
		m.sigBlocked = make(chan os.Signal, 1)
		signal.Notify(m.sigBlocked, syscall.SIGINT, syscall.SIGTERM)
	}

	return tea.Batch(m.countdown.Start(), m.runFlashSubStep())
}

// unblockSignals restores default signal handling after flash completes.
func (m *FlashModel) unblockSignals() {
	if m.sigBlocked != nil {
		signal.Stop(m.sigBlocked)
		m.sigBlocked = nil
	}
}

// flashCmdTimeout is the per-command timeout for each flash sub-step.
// This prevents a single hung fastboot command from blocking until the
// hardware watchdog reboots the device mid-flash (which causes a soft-brick).
// 45 seconds is generous for any individual command while staying well under
// the total 160-second watchdog budget.
const flashCmdTimeout = 45 * time.Second

func (m FlashModel) runFlashSubStep() tea.Cmd {
	cmd := m.flashCmds[m.flashStep]
	runner := m.svc.Runner
	dustbuilderDir := m.ws.DustbuilderDir()
	// Capture state values needed by the closure (Bubbletea value-type safety)
	expectedConfig := ""
	if m.state != nil {
		expectedConfig = m.state.ConfigValue
	}
	return func() tea.Msg {
		fb := exec.NewFastboot(runner, dustbuilderDir)
		ctx, cancel := context.WithTimeout(context.Background(), flashCmdTimeout)
		defer cancel()

		// First command (getvar config) — verify device identity
		if cmd.Args[0] == "getvar" {
			val, err := fb.GetVar(ctx, cmd.Args[1])
			if err != nil {
				return tui.FlashStepMsg{Command: cmd.Label, Err: err}
			}
			// C1: Verify config matches what was captured during recon
			if expectedConfig != "" && val != expectedConfig {
				return tui.FlashStepMsg{
					Command: cmd.Label,
					Err: fmt.Errorf(
						"CONFIG VALUE MISMATCH — WRONG DEVICE OR CHANGED STATE\n"+
							"  Expected (from recon): %s\n"+
							"  Got (from device):     %s\n\n"+
							"The firmware was built for a different config. Do NOT flash.\n"+
							"Power off the robot (hold power 15s) and verify you have the correct device.",
						expectedConfig, val),
				}
			}
			return tui.FlashStepMsg{Command: cmd.Label, Success: true, Output: val}
		}

		_, err := fb.RunChecked(ctx, cmd.Args...)
		if err != nil {
			return tui.FlashStepMsg{Command: cmd.Label, Err: err}
		}
		return tui.FlashStepMsg{Command: cmd.Label, Success: true}
	}
}

func (m FlashModel) runStep(stepID int) tea.Cmd {
	idx := stepID - 1
	m.steps[idx].State = tui.StepRunning

	switch stepID {
	case flashStepLoadState:
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			state, err := workspace.LoadState(statePath)
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("load state: %w", err)}
			}
			if !state.IsPhaseComplete("recon") {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("recon phase not complete. Run 'dreame-root recon' first")}
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: state}
		}

	case flashStepUnpackZip:
		zipPath := m.zipPath
		dustbuilderDir := m.ws.DustbuilderDir()
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// Create placeholder firmware files — no real zip exists in dry-run
				os.MkdirAll(dustbuilderDir, 0o755)
				for _, f := range expectedFlashFiles {
					os.WriteFile(filepath.Join(dustbuilderDir, f),
						[]byte(fmt.Sprintf("[dry-run placeholder: %s]", f)), 0o644)
				}
				return tui.StepCompleteMsg{StepID: stepID}
			}
			zipInfo, err := os.Stat(zipPath)
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("zip file not found: %s", zipPath)}
			}
			// Check available disk space — on Debian Live, workspace is often in RAM
			if err := checkDiskSpace(dustbuilderDir, zipInfo.Size()*2); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if err := unpackZip(zipPath, dustbuilderDir); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("unpack zip: %w", err)}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case flashStepVerifyFiles:
		dustbuilderDir := m.ws.DustbuilderDir()
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// Files are placeholders — skip all verification
				return tui.StepCompleteMsg{StepID: stepID}
			}
			// Minimum expected sizes (conservative — catches 0-byte / corrupt files)
			minSizes := map[string]int64{
				"check.txt":  8,             // short hash string
				"toc1.img":   4 * 1024,      // at least 4 KB
				"boot.img":   1024 * 1024,   // at least 1 MB
				"rootfs.img": 10 * 1024 * 1024, // at least 10 MB
				"fsbl.bin":   1024,           // at least 1 KB
				"payload.bin": 1024,          // at least 1 KB
			}
			for _, f := range expectedFlashFiles {
				p := filepath.Join(dustbuilderDir, f)
				info, err := os.Stat(p)
				if err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("missing required file: %s (is this the correct dustbuilder zip?)", f)}
				}
				if minSize, ok := minSizes[f]; ok && info.Size() < minSize {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf(
						"file %s is too small: %d bytes (expected at least %d bytes). "+
							"The zip may be corrupt or incomplete — do NOT flash these files", f, info.Size(), minSize)}
				}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case flashStepReadCheck:
		// Capture state pointer for closure (Bubbletea value-type safety)
		state := m.state
		dustbuilderDir := m.ws.DustbuilderDir()
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			var checkValue string
			if isDryRun {
				checkValue = "dryrun-check-value"
			} else {
				checkData, err := os.ReadFile(filepath.Join(dustbuilderDir, "check.txt"))
				if err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("read check.txt: %w", err)}
				}
				checkValue = strings.TrimSpace(string(checkData))
				if err := validateCheckValue(checkValue); err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("invalid check.txt: %w", err)}
				}
			}
			configVal := ""
			if state != nil {
				state.Files.CheckValue = checkValue
				configVal = state.ConfigValue
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: flashCheckResult{
				checkValue: checkValue,
				configVal:  configVal,
			}}
		}

	case flashStepVerifyFEL:
		runner := m.svc.Runner
		return func() tea.Msg {
			fel := exec.NewFEL(runner)
			ctx := context.Background()
			if err := fel.Verify(ctx); err != nil {
				return flashFELFailedMsg{err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case flashStepBootFastboot:
		runner := m.svc.Runner
		dustbuilderDir := m.ws.DustbuilderDir()
		fsblPath := filepath.Join(dustbuilderDir, "fsbl.bin")
		payloadPath := filepath.Join(dustbuilderDir, "payload.bin")
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			fel := exec.NewFEL(runner)
			fb := exec.NewFastboot(runner, dustbuilderDir)
			ctx := context.Background()
			if err := fel.BootToFastboot(ctx, fsblPath, payloadPath, fb); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("boot to fastboot: %w", err)}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case flashStepReboot:
		runner := m.svc.Runner
		dustbuilderDir := m.ws.DustbuilderDir()
		return func() tea.Msg {
			fb := exec.NewFastboot(runner, dustbuilderDir)
			ctx := context.Background()
			if err := fb.Reboot(ctx); err != nil {
				// Non-fatal but warn — robot may reboot on its own via watchdog
				return tui.StepCompleteMsg{StepID: stepID, Result: "reboot command failed: " + err.Error() + " (robot may reboot on its own)"}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case flashStepSaveState:
		state := m.state
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			if state == nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("no state loaded")}
			}
			if err := state.CompletePhase("flash"); err != nil {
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

// flashCheckResult carries the check.txt and config values from the read step.
type flashCheckResult struct {
	checkValue string
	configVal  string
}

// flashFELFailedMsg triggers retry prompt in flash phase.
type flashFELFailedMsg struct {
	err error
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

// checkDiskSpace verifies there's enough free space in the target directory.
// On Debian Live, the workspace is often in RAM (tmpfs), so space is limited.
func checkDiskSpace(dir string, requiredBytes int64) error {
	// Ensure directory exists for statfs
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		// Non-fatal — can't check, proceed anyway
		return nil
	}
	available := int64(stat.Bavail) * int64(stat.Bsize)
	if available < requiredBytes {
		return fmt.Errorf("insufficient disk space: %d MB available, need at least %d MB. "+
			"On Debian Live, workspace is in RAM — use --workspace /mnt/<usb-drive>/dreame-workspace",
			available/(1024*1024), requiredBytes/(1024*1024))
	}
	return nil
}

// validateCheckValue verifies the check.txt content looks like a valid
// dustbuilder check value (hex string, reasonable length). Catches corrupted
// or wrong files before they're passed to "fastboot oem dust <value>".
func validateCheckValue(value string) error {
	if len(value) == 0 {
		return fmt.Errorf("check.txt is empty")
	}
	if len(value) < 8 {
		return fmt.Errorf("check value too short (%d chars): %q — is this the correct dustbuilder zip?", len(value), value)
	}
	if len(value) > 256 {
		return fmt.Errorf("check value too long (%d chars) — check.txt may be corrupted or is not the expected file", len(value))
	}
	for _, c := range value {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return fmt.Errorf("check value contains non-hex character %q — check.txt may be corrupted", string(c))
		}
	}
	return nil
}
