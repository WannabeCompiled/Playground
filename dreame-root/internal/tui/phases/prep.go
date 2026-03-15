package phases

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"charm.land/bubbles/v2/spinner"

	"dreame-root/internal/download"
	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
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

const totalPrepSteps = 10

// Prep step IDs.
const (
	prepStepSafety = iota + 1
	prepStepPackages
	prepStepVerifyTools
	prepStepWorkspace
	prepStepStage1
	prepStepHttpbridge
	prepStepValetudo
	prepStepUdev
	prepStepReadme
	prepStepSave
)

// PrepModel is the Bubbletea model for the prep phase.
type PrepModel struct {
	ws          *workspace.Workspace
	log         *logger.Logger
	altScreen   bool
	currentStep int
	steps       []tui.StepModel
	spinner     spinner.Model
	state       *workspace.State
	vmWarning   string
	fsWarning   string
	Err         error
	done        bool
}

// NewPrepModel creates a new prep phase model.
func NewPrepModel(ws *workspace.Workspace, log *logger.Logger, altScreen bool) PrepModel {
	labels := []string{
		"Running safety checks",
		"Installing system packages",
		"Verifying tool versions",
		"Creating workspace directories",
		"Downloading stage1 FEL package",
		"Downloading valetudo-helper-httpbridge",
		"Downloading Valetudo (aarch64)",
		"Setting up udev rules",
		"Generating workspace README",
		"Saving state",
	}

	steps := make([]tui.StepModel, len(labels))
	for i, l := range labels {
		steps[i] = tui.NewStep(i+1, totalPrepSteps, l)
	}

	s := spinner.New(spinner.WithSpinner(spinner.Dot))

	return PrepModel{
		ws:        ws,
		log:       log,
		altScreen: altScreen,
		steps:     steps,
		spinner:   s,
	}
}

func (m PrepModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.runStep(prepStepSafety))
}

func (m PrepModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			return m, tea.Quit
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		// Update spinner in current running step
		for i := range m.steps {
			if m.steps[i].State == tui.StepRunning {
				m.steps[i].Spinner = m.spinner
			}
		}
		return m, cmd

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

		// Handle step-specific results
		switch msg.StepID {
		case prepStepSafety:
			if result, ok := msg.Result.(prepSafetyResult); ok {
				m.vmWarning = result.vmWarn
				m.fsWarning = result.fsWarn
			}
		case prepStepVerifyTools:
			if state, ok := msg.Result.(*workspace.State); ok {
				m.state = state
			}
		}

		// Advance to next step
		nextStep := msg.StepID + 1
		if nextStep > totalPrepSteps {
			m.done = true
			return m, tea.Quit
		}
		return m, m.runStep(nextStep)
	}

	return m, nil
}

func (m PrepModel) View() tea.View {
	var b strings.Builder

	b.WriteString("\n")
	b.WriteString(tui.StyleBanner.Render("PHASE 0: PREP"))
	b.WriteString("\n\n")

	for i := range m.steps {
		b.WriteString(m.steps[i].View())
		b.WriteString("\n")
	}

	if m.fsWarning != "" {
		b.WriteString("\n")
		b.WriteString(tui.StyleDangerBox.Render(tui.IconWarning + " " + m.fsWarning))
		b.WriteString("\n")
	}

	if m.vmWarning != "" {
		b.WriteString("\n")
		b.WriteString(tui.StyleWarn.Render(tui.IconWarning + " " + m.vmWarning))
		b.WriteString("\n")
	}

	if m.done && m.Err == nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleBanner.Render("PREP COMPLETE"))
		b.WriteString("\n\n")
		b.WriteString(tui.StyleSuccess.Render(tui.IconCheck+" Workspace ready at: "+m.ws.Base) + "\n")
		b.WriteString(tui.StyleInfo.Render("Next step: dreame-root recon") + "\n")
	}

	if m.Err != nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render("Error: "+m.Err.Error()) + "\n")
	}

	return tea.View{Content: b.String(), AltScreen: m.altScreen}
}

func (m PrepModel) runStep(stepID int) tea.Cmd {
	idx := stepID - 1
	m.steps[idx].State = tui.StepRunning

	switch stepID {
	case prepStepSafety:
		return func() tea.Msg {
			if err := tui.RequireRoot(); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			vmWarn := tui.DetectVM()
			fsWarn := tui.DetectEphemeralFS(m.ws.Base)
			if err := tui.CheckUSBControllers(); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: prepSafetyResult{vmWarn: vmWarn, fsWarn: fsWarn}}
		}

	case prepStepPackages:
		return func() tea.Msg {
			runner := exec.NewRunner(m.log)
			// Update package lists first (essential on Debian Live where lists may be stale)
			updateRes, err := runner.Run(context.Background(), "apt-get", "update", "-y")
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("apt-get update: %w", err)}
			}
			if updateRes.ExitCode != 0 {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("apt-get update failed: %s", updateRes.Stderr)}
			}
			packages := []string{"sunxi-tools", "android-sdk-platform-tools", "zip", "unzip", "wget", "curl", "openssh-client"}
			args := append([]string{"install", "-y"}, packages...)
			res, err := runner.Run(context.Background(), "apt-get", args...)
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if res.ExitCode != 0 {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("apt-get install failed: %s", res.Stderr)}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepVerifyTools:
		return func() tea.Msg {
			runner := exec.NewRunner(m.log)
			state, err := workspace.LoadState(m.ws.StatePath())
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}

			felRes, err := runner.Run(context.Background(), "sunxi-fel", "--version")
			if err != nil {
				felRes, err = runner.Run(context.Background(), "sunxi-fel")
				if err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("sunxi-fel not found: %w", err)}
				}
			}
			state.ToolVersions.SunxiFel = firstLine(strings.TrimSpace(felRes.Stdout + felRes.Stderr))

			fbRes, err := runner.Run(context.Background(), "fastboot", "--version")
			if err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("fastboot not found: %w", err)}
			}
			state.ToolVersions.Fastboot = firstLine(strings.TrimSpace(fbRes.Stdout))

			return tui.StepCompleteMsg{StepID: stepID, Result: state}
		}

	case prepStepWorkspace:
		return func() tea.Msg {
			if err := m.ws.Init(); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepStage1:
		return func() tea.Msg {
			fsblPath := m.ws.Path("stage1", "fsbl_ddr4.bin")
			if download.FileExists(fsblPath, 1000, 0) {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := download.ExtractTarGz(context.Background(), stage1URL, m.ws.Stage1Dir(), nil); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepHttpbridge:
		return func() tea.Msg {
			path := m.ws.Path("valetudo", "valetudo-helper-httpbridge")
			if download.FileExists(path, 1000, 0) {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := download.File(context.Background(), httpbridgeURL, path, 0, 0, nil); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if err := os.Chmod(path, 0o755); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepValetudo:
		return func() tea.Msg {
			path := m.ws.Path("valetudo", "valetudo")
			if download.FileExists(path, 1000, 0) {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := download.File(context.Background(), valetudoURL, path, 0, 0, nil); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if err := os.Chmod(path, 0o755); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepUdev:
		return func() tea.Msg {
			if err := os.WriteFile(udevRulesPath, []byte(udevRules), 0o644); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			runner := exec.NewRunner(m.log)
			runner.Run(context.Background(), "udevadm", "control", "--reload-rules")
			runner.Run(context.Background(), "udevadm", "trigger")
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepReadme:
		return func() tea.Msg {
			readme := `# Dreame X40 Ultra — Valetudo Rooting Workspace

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
`
			if err := os.WriteFile(m.ws.Path("README.md"), []byte(readme), 0o644); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepSave:
		return func() tea.Msg {
			state := m.state
			if state == nil {
				// Fallback: load from disk if state wasn't captured
				var err error
				state, err = workspace.LoadState(m.ws.StatePath())
				if err != nil {
					return tui.StepCompleteMsg{StepID: stepID, Err: fmt.Errorf("load state: %w", err)}
				}
			}
			state.RobotModel = "dreame.vacuum.r2338"
			if err := state.CompletePhase("prep"); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if err := state.Save(m.ws.StatePath()); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}
	}

	return nil
}

// prepSafetyResult carries results from the safety check step.
type prepSafetyResult struct {
	vmWarn string
	fsWarn string
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			return l
		}
	}
	return s
}
