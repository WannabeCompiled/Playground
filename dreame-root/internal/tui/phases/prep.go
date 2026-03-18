package phases

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"charm.land/bubbles/v2/spinner"

	"dreame-root/internal/logger"
	"dreame-root/internal/services"
	"dreame-root/internal/tui"
	"dreame-root/internal/workspace"
)

const (
	stage1URL     = "https://builder.dontvacuum.me/nextgen/dust-fel-mr813.tar.gz"
	valetudoURL   = "https://github.com/Hypfer/Valetudo/releases/latest/download/valetudo-aarch64"
	httpbridgeURL = "https://github.com/Hypfer/valetudo-helper-httpbridge/releases/latest/download/valetudo-helper-httpbridge-amd64"

)

const totalPrepSteps = 9

// Prep step IDs.
const (
	prepStepSafety = iota + 1
	prepStepPackages
	prepStepVerifyTools
	prepStepWorkspace
	prepStepStage1
	prepStepHttpbridge
	prepStepValetudo
	prepStepReadme
	prepStepSave
)

// PrepModel is the Bubbletea model for the prep phase.
type PrepModel struct {
	ws            *workspace.Workspace
	log           *logger.Logger
	svc           *services.Services
	altScreen     bool
	currentStep   int
	steps         []tui.StepModel
	spinner       spinner.Model
	state         *workspace.State
	vmWarning     string
	fsWarning     string
	Err           error
	done          bool
	waitingForKey bool // dry-run only: pause for keypress before exit
}

// NewPrepModel creates a new prep phase model.
func NewPrepModel(ws *workspace.Workspace, svc *services.Services, altScreen bool) PrepModel {
	labels := []string{
		"Running safety checks",
		"Installing system packages",
		"Verifying tool versions",
		"Creating workspace directories",
		"Downloading stage1 FEL package",
		"Downloading valetudo-helper-httpbridge",
		"Downloading Valetudo (aarch64)",
		"Generating workspace README",
		"Saving state",
	}

	steps := make([]tui.StepModel, len(labels))
	for i, l := range labels {
		steps[i] = tui.NewStep(i+1, totalPrepSteps, l, svc.Verbose)
	}

	s := spinner.New(spinner.WithSpinner(spinner.Dot))

	return PrepModel{
		ws:        ws,
		log:       svc.Logger,
		svc:       svc,
		altScreen: altScreen,
		steps:     steps,
		spinner:   s,
	}
}

func (m PrepModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.runStep(prepStepSafety), m.listenForCmd())
}

// listenForCmd returns a Cmd that waits for one command notification on
// svc.CmdCh and delivers it as a CmdNotifyMsg. Returns nil when verbose
// mode is disabled.
func (m PrepModel) listenForCmd() tea.Cmd {
	if m.svc.CmdCh == nil {
		return nil
	}
	return func() tea.Msg {
		return tui.CmdNotifyMsg{Cmd: <-m.svc.CmdCh}
	}
}

func (m PrepModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			return m, tea.Quit
		}
		if m.waitingForKey {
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

	case tui.CmdNotifyMsg:
		for i := range m.steps {
			if m.steps[i].State == tui.StepRunning {
				m.steps[i].AppendCmd(msg.Cmd)
			}
		}
		return m, m.listenForCmd()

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
			if m.svc.DryRun {
				m.waitingForKey = true
				return m, nil // wait for keypress before exit
			}
			return m, tea.Quit
		}
		return m, m.runStep(nextStep)
	}

	return m, nil
}

func (m PrepModel) View() tea.View {
	var b strings.Builder

	b.WriteString("\n")
	banner := "PHASE 0: PREP"
	if m.svc.DryRun {
		banner += " [DRY RUN]"
	}
	b.WriteString(tui.StyleBanner.Render(banner))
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
		if m.waitingForKey {
			b.WriteString("\n")
			b.WriteString(tui.StyleInfo.Render("Press any key to exit...") + "\n")
		}
	}

	if m.Err != nil {
		b.WriteString("\n")
		b.WriteString(tui.StyleError.Render("Error: "+m.Err.Error()) + "\n")
	}

	return tea.View{Content: b.String(), AltScreen: m.altScreen && !m.done}
}

func (m PrepModel) runStep(stepID int) tea.Cmd {
	idx := stepID - 1
	m.steps[idx].State = tui.StepRunning

	switch stepID {
	case prepStepSafety:
		checker := m.svc.Checker
		wsBase := m.ws.Base
		return func() tea.Msg {
			if err := checker.RequireRoot(); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			vmWarn := checker.DetectVM()
			fsWarn := checker.DetectEphemeralFS(wsBase)
			if err := checker.CheckUSBControllers(); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID, Result: prepSafetyResult{vmWarn: vmWarn, fsWarn: fsWarn}}
		}

	case prepStepPackages:
		runner := m.svc.Runner
		return func() tea.Msg {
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
		runner := m.svc.Runner
		statePath := m.ws.StatePath()
		return func() tea.Msg {
			state, err := workspace.LoadState(statePath)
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
		dl := m.svc.Downloader
		fsblPath := m.ws.Path("stage1", "fsbl_ddr4.bin")
		stage1Dir := m.ws.Stage1Dir()
		return func() tea.Msg {
			if dl.FileExists(fsblPath, 1000, 0) {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := dl.ExtractTarGz(context.Background(), stage1URL, stage1Dir, nil); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepHttpbridge:
		dl := m.svc.Downloader
		path := m.ws.Path("valetudo", "valetudo-helper-httpbridge")
		return func() tea.Msg {
			if dl.FileExists(path, 1000, 0) {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := dl.File(context.Background(), httpbridgeURL, path, 0, 0, nil); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if err := os.Chmod(path, 0o755); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			return tui.StepCompleteMsg{StepID: stepID}
		}

	case prepStepValetudo:
		dl := m.svc.Downloader
		path := m.ws.Path("valetudo", "valetudo")
		return func() tea.Msg {
			if dl.FileExists(path, 1000, 0) {
				return tui.StepCompleteMsg{StepID: stepID}
			}
			if err := dl.File(context.Background(), valetudoURL, path, 0, 0, nil); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
			if err := os.Chmod(path, 0o755); err != nil {
				return tui.StepCompleteMsg{StepID: stepID, Err: err}
			}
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
