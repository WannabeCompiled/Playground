package phases

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/bubbles/v2/spinner"

	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

const totalReconSteps = 16

// Recon step IDs.
const (
	reconStepLoadState = iota + 1
	reconStepFELInstructions
	reconStepVerifyFEL
	reconStepBootFastboot
	reconStepDustVersion
	reconStepConfigValue
	reconStepSampleDustx100
	reconStepOemStage1
	reconStepSampleDustx101
	reconStepOemStage2
	reconStepSampleDustx102
	reconStepPackageZip
	reconStepCopyBackup
	reconStepReboot
	reconStepNextSteps
	reconStepSaveState
)

// reconPhaseState tracks the current interactive state.
type reconPhaseState int

const (
	reconStateRunning reconPhaseState = iota
	reconStateWaitingFEL    // waiting for Enter after FEL instructions
	reconStateRetryFEL      // FEL verify failed, asking retry y/n
	reconStateShowNextSteps // showing next steps, waiting for Enter
)

// ReconModel is the Bubbletea model for the recon phase.
type ReconModel struct {
	ws        *workspace.Workspace
	log       *logger.Logger
	svc       *services.Services
	altScreen bool

	steps   []tui.StepModel
	spinner spinner.Model
	state   *workspace.State
	Err     error
	done    bool

	phaseState      reconPhaseState
	prompt          tui.PromptModel
	configValue     string
	felError        string
	nextSteps       string
	dustVersionWarn string
}

// NewReconModel creates a new recon phase model.
func NewReconModel(ws *workspace.Workspace, svc *services.Services, altScreen bool) ReconModel {
	labels := []string{
		"Loading state",
		"Prepare to enter FEL mode",
		"Verifying FEL connection",
		"Booting to fastboot via FEL",
		"Getting dust version",
		"Getting config value",
		"Sampling data (dustx100.bin, ~400MB)",
		"Running oem stage1",
		"Sampling data (dustx101.bin, ~400MB)",
		"Running oem stage2",
		"Sampling data (dustx102.bin, ~400MB)",
		"Packaging samples zip",
		"Copying samples zip to backups",
		"Rebooting robot",
		"Recon complete!",
		"Saving state",
	}

	steps := make([]tui.StepModel, len(labels))
	for i, l := range labels {
		steps[i] = tui.NewStep(i+1, totalReconSteps, l, svc.Verbose)
	}

	s := spinner.New(spinner.WithSpinner(spinner.Dot))

	return ReconModel{
		ws:        ws,
		log:       svc.Logger,
		svc:       svc,
		altScreen: altScreen,
		steps:     steps,
		spinner:   s,
	}
}

func (m ReconModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.runStep(reconStepLoadState), m.listenForCmd())
}

func (m ReconModel) listenForCmd() tea.Cmd {
	if m.svc.CmdCh == nil {
		return nil
	}
	return func() tea.Msg {
		return tui.CmdNotifyMsg{Cmd: <-m.svc.CmdCh}
	}
}

func (m ReconModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			return m, tea.Quit
		}

		// Handle interactive states
		switch m.phaseState {
		case reconStateWaitingFEL, reconStateShowNextSteps:
			var cmd tea.Cmd
			m.prompt, cmd = m.prompt.Update(msg)
			return m, cmd

		case reconStateRetryFEL:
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

	case tui.PromptResultMsg:
		switch m.phaseState {
		case reconStateWaitingFEL:
			m.phaseState = reconStateRunning
			return m, m.runStep(reconStepVerifyFEL)

		case reconStateRetryFEL:
			if msg.Confirmed {
				m.felError = ""
				m.phaseState = reconStateRunning
				return m, m.runStep(reconStepVerifyFEL)
			}
			m.steps[reconStepVerifyFEL-1].State = tui.StepFailed
			m.steps[reconStepVerifyFEL-1].Error = "FEL verification aborted by user"
			m.Err = fmt.Errorf("FEL verification aborted by user")
			m.done = true
			return m, tea.Quit

		case reconStateShowNextSteps:
			// User acknowledged next steps, proceed to save
			m.phaseState = reconStateRunning
			return m, m.runStep(reconStepSaveState)
		}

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

		// Handle step-specific transitions
		switch msg.StepID {
		case reconStepLoadState:
			if state, ok := msg.Result.(*workspace.State); ok {
				m.state = state
			}
			// Show FEL instructions and wait for Enter
			m.steps[reconStepFELInstructions-1].State = tui.StepRunning
			m.phaseState = reconStateWaitingFEL
			m.prompt = tui.NewContinuePrompt("Press Enter when ready...")
			return m, nil

		case reconStepVerifyFEL:
			// FEL verified, boot to fastboot
			return m, m.runStep(reconStepBootFastboot)

		case reconStepDustVersion:
			if warn, ok := msg.Result.(string); ok && warn != "" {
				m.dustVersionWarn = warn
			}
			return m, m.runStep(reconStepConfigValue)

		case reconStepConfigValue:
			if val, ok := msg.Result.(string); ok {
				m.configValue = val
			}
			return m, m.runStep(reconStepSampleDustx100)

		case reconStepNextSteps:
			// Show next steps, wait for Enter
			m.phaseState = reconStateShowNextSteps
			m.prompt = tui.NewContinuePrompt("Press Enter to save and finish...")
			return m, nil

		default:
			// Linear progression for most steps
			nextStep := msg.StepID + 1
			if nextStep > totalReconSteps {
				m.done = true
				return m, tea.Quit
			}
			return m, m.runStep(nextStep)
		}

	case reconFELFailedMsg:
		m.felError = msg.err.Error()
		m.phaseState = reconStateRetryFEL
		m.prompt = tui.NewYesNoPrompt("Retry FEL verification?")
		return m, nil

	case reconNextStepsMsg:
		m.steps[reconStepNextSteps-1].State = tui.StepSuccess
		zipPath := m.ws.Path("samples", "dreame_x40ultra_samples.zip")
		m.nextSteps = fmt.Sprintf(`  1. Power off the robot: hold power button for 15 seconds
  2. Unplug USB cable
  3. Go to https://builder.dontvacuum.me
  4. Select robot model: Dreame X40 Ultra
  5. Enter config value: %s
  6. Select "Create FEL image (for initial rooting via USB)"
  7. Submit and wait for email with download link
  8. If config value is rejected, upload samples zip to:
     https://check.builder.dontvacuum.me/

  Samples zip location: %s

  IMPORTANT: If running from Debian Live (RAM-based), save your workspace
  before shutting down:
    dreame-root snapshot /mnt/<usb-drive>/`, msg.configVal, zipPath)
		m.phaseState = reconStateShowNextSteps
		m.prompt = tui.NewContinuePrompt("Press Enter to save and finish...")
		return m, nil

	case tui.StatusUpdateMsg:
		// FEL status updates — could display somewhere if needed
		return m, nil
	}

	return m, nil
}

func (m ReconModel) View() tea.View {
	var b strings.Builder

	b.WriteString("\n")
	banner := "PHASE 1: RECON"
	if m.svc.DryRun {
		banner += " [DRY RUN]"
	}
	b.WriteString(tui.StyleBanner.Render(banner))
	b.WriteString("\n\n")

	for i := range m.steps {
		b.WriteString(m.steps[i].View())
		b.WriteString("\n")
	}

	// Show FEL instructions when waiting
	if m.phaseState == reconStateWaitingFEL {
		b.WriteString("\n")
		instructions := tui.NewInstructions("PHYSICAL STEPS TO ENTER FEL MODE", felInstructions)
		b.WriteString(instructions.View())
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Show FEL retry prompt
	if m.phaseState == reconStateRetryFEL {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render(tui.IconCross+" FEL verification failed: "+m.felError) + "\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	// Show dust version warning if applicable
	if m.dustVersionWarn != "" {
		b.WriteString("\n")
		b.WriteString(tui.StyleWarn.Render(tui.IconWarning + " " + m.dustVersionWarn) + "\n")
	}

	// Show config value banner when available
	if m.configValue != "" && !m.done {
		b.WriteString("\n")
		configBox := tui.StyleBanner.Render(fmt.Sprintf("CONFIG VALUE: %s", m.configValue))
		b.WriteString(configBox)
		b.WriteString("\n")
		b.WriteString(tui.StyleWarn.Render(tui.IconWarning+" Write this down! You need it for dustbuilder.") + "\n")
	}

	// Show next steps when waiting
	if m.phaseState == reconStateShowNextSteps {
		b.WriteString("\n")
		b.WriteString(tui.StyleBold.Render("NEXT STEPS") + "\n")
		b.WriteString(m.nextSteps)
		b.WriteString("\n")
		b.WriteString(m.prompt.View())
		b.WriteString("\n")
	}

	if m.done && m.Err == nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleBanner.Render("RECON COMPLETE"))
		b.WriteString("\n\n")
		b.WriteString(tui.StyleSuccess.Render(tui.IconCheck+" All data samples captured") + "\n")
		b.WriteString(tui.StyleInfo.Render("Next step: download firmware from dustbuilder, then run:") + "\n")
		b.WriteString(tui.StyleInfo.Render("  dreame-root flash <path-to-dustbuilder-zip>") + "\n")
	}

	if m.Err != nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render("Error: "+m.Err.Error()) + "\n")
	}

	return tea.View{Content: b.String(), AltScreen: m.altScreen && !m.done}
}

const felInstructions = `  1. Plug breakout PCB into robot debug connector
  2. Ensure USB OTG ID Jumper is NOT set
  3. Plug USB cable into breakout PCB Micro USB port (don't connect to laptop yet)
  4. Press and hold PCB button
  5. While holding PCB button, also press and hold robot power button
  6. After 5 seconds, release robot power button (keep holding PCB button)
  7. Hold PCB button for 3 more seconds, then release
  8. Robot button LEDs should pulse
  9. Now plug USB cable into laptop`

func (m ReconModel) runStep(stepID int) tea.Cmd {
	idx := stepID - 1
	m.steps[idx].State = tui.StepRunning

	switch stepID {
	case reconStepLoadState:
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			state, err := workspace.LoadState(statePath)
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("load state: %w", err)}
			}
			if !state.IsPhaseComplete("prep") {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("prep phase not complete. Run 'dreame-root prep' first")}
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: state}
		}

	case reconStepVerifyFEL:
		runner := m.svc.Runner
		return func() tea.Msg {
			fel := exec.NewFEL(runner)
			ctx := context.Background()
			if err := fel.Verify(ctx); err != nil {
				// Return the error as Result (not Err) so we can prompt retry
				return reconFELFailedMsg{err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case reconStepBootFastboot:
		runner := m.svc.Runner
		samplesDir := m.ws.SamplesDir()
		fsblPath := m.ws.Path("stage1", "fsbl_ddr4.bin")
		payloadPath := m.ws.Path("stage1", "payload.bin")
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// Skip the real FEL→fastboot boot sequence (includes 5s+ sleep and device polling)
				return tui.StepCompleteMsg{StepID: stepID}
			}
			fel := exec.NewFEL(runner)
			fb := exec.NewFastboot(runner, samplesDir)
			ctx := context.Background()
			if err := fel.BootToFastboot(ctx, fsblPath, payloadPath, fb); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("boot to fastboot: %w", err)}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case reconStepDustVersion:
		runner := m.svc.Runner
		samplesDir := m.ws.SamplesDir()
		state := m.state
		return func() tea.Msg {
			fb := exec.NewFastboot(runner, samplesDir)
			ctx := context.Background()
			dustVer, err := fb.GetVar(ctx, "dustversion")
			if err != nil {
				// Non-fatal but warn the user
				return tui.StepCompleteMsg{StepID: stepID, Result: "Could not read dust version: " + err.Error()}
			}
			if state != nil {
				state.DustVersion = dustVer
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case reconStepConfigValue:
		runner := m.svc.Runner
		samplesDir := m.ws.SamplesDir()
		state := m.state
		return func() tea.Msg {
			fb := exec.NewFastboot(runner, samplesDir)
			ctx := context.Background()
			configVal, err := fb.GetVar(ctx, "config")
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("get config value: %w", err)}
			}
			if state != nil {
				state.ConfigValue = configVal
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: configVal}
		}

	case reconStepSampleDustx100:
		return m.runSample(stepID, "dustx100.bin")

	case reconStepOemStage1:
		return m.runOemCommand(stepID, "stage1")

	case reconStepSampleDustx101:
		return m.runSample(stepID, "dustx101.bin")

	case reconStepOemStage2:
		return m.runOemCommand(stepID, "stage2")

	case reconStepSampleDustx102:
		return m.runSample(stepID, "dustx102.bin")

	case reconStepPackageZip:
		runner := m.svc.Runner
		samplesDir := m.ws.SamplesDir()
		zipPath := m.ws.Path("samples", "dreame_x40ultra_samples.zip")
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// Create a placeholder zip — real zip command would fail on placeholder sample files
				os.WriteFile(zipPath, []byte("[dry-run placeholder zip]"), 0o644)
				return tui.StepCompleteMsg{StepID: stepID}
			}
			ctx := context.Background()
			res, err := runner.RunInDir(ctx, samplesDir, "zip",
				zipPath, "dustx100.bin", "dustx101.bin", "dustx102.bin")
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("zip samples: %w", err)}
			}
			if res.ExitCode != 0 {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("zip failed: %s", res.Stderr)}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case reconStepCopyBackup:
		state := m.state
		zipPath := m.ws.Path("samples", "dreame_x40ultra_samples.zip")
		backupZipPath := m.ws.Path("backups", "dreame_x40ultra_samples.zip")
		isDryRun := m.svc.DryRun
		return func() tea.Msg {
			if isDryRun {
				// Create placeholder backup and skip file info computation
				os.WriteFile(backupZipPath, []byte("[dry-run placeholder backup]"), 0o644)
				return tui.StepCompleteMsg{StepID: stepID}
			}
			data, err := os.ReadFile(zipPath)
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("read samples zip: %w", err)}
			}
			if err := os.WriteFile(backupZipPath, data, 0o644); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("write backup zip: %w", err)}
			}
			// Update state with file info including SHA256
			if state != nil {
				fi, err := workspace.ComputeFileInfo(zipPath, "samples/dreame_x40ultra_samples.zip")
				if err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("compute file info: %w", err)}
				}
				state.Files.SamplesZip = fi
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case reconStepReboot:
		runner := m.svc.Runner
		samplesDir := m.ws.SamplesDir()
		return func() tea.Msg {
			fb := exec.NewFastboot(runner, samplesDir)
			ctx := context.Background()
			// Non-fatal — robot may already be rebooting or user powers off manually
			fb.Reboot(ctx)
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case reconStepNextSteps:
		state := m.state
		return func() tea.Msg {
			configVal := ""
			if state != nil {
				configVal = state.ConfigValue
			}
			// Build next steps text — stored in model for View
			return reconNextStepsMsg{configVal: configVal}
		}

	case reconStepSaveState:
		state := m.state
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			if state == nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("no state loaded")}
			}
			if err := state.CompletePhase("recon"); err != nil {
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

func (m ReconModel) runSample(stepID int, filename string) tea.Cmd {
	runner := m.svc.Runner
	samplesDir := m.ws.SamplesDir()
	path := m.ws.Path("samples", filename)
	isDryRun := m.svc.DryRun
	return func() tea.Msg {
		fb := exec.NewFastboot(runner, samplesDir)
		ctx := context.Background()
		if _, err := fb.GetStaged(ctx, path); err != nil {
			return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("get_staged %s: %w", filename, err)}
		}
		// In dry-run mode, create a placeholder file and skip size verification
		if isDryRun {
			os.WriteFile(path, []byte("[dry-run sample data]"), 0o644)
			return tui.StepCompleteMsg{StepID: stepID}
		}
		if err := verifySampleSize(path); err != nil {
			return tui.StepCompleteMsg{StepID: stepID, Err: err}
		}
		return tui.StepCompleteMsg{StepID: stepID}
	}
}

func (m ReconModel) runOemCommand(stepID int, stage string) tea.Cmd {
	runner := m.svc.Runner
	samplesDir := m.ws.SamplesDir()
	return func() tea.Msg {
		fb := exec.NewFastboot(runner, samplesDir)
		ctx := context.Background()
		if _, err := fb.RunChecked(ctx, "oem", stage); err != nil {
			return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("oem %s: %w", stage, err)}
		}
		return tui.StepCompleteMsg{StepID: stepID}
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
	return nil
}

// reconFELFailedMsg is an internal message for FEL verification failure (triggers retry prompt).
type reconFELFailedMsg struct {
	err error
}

// reconNextStepsMsg carries next-steps info for display.
type reconNextStepsMsg struct {
	configVal string
}
