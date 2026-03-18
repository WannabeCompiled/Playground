package tui

import "time"

// StepCompleteMsg signals that an async step finished.
type StepCompleteMsg struct {
	StepID int
	Result any
	Err    error
}

// StatusUpdateMsg carries a status line from FEL/fastboot operations.
type StatusUpdateMsg struct {
	Text string
}

// ProgressMsg reports download/transfer progress.
type ProgressMsg struct {
	ID       string
	Current  int64
	Total    int64
	Complete bool
}

// CountdownTickMsg is sent every second during flash countdown.
type CountdownTickMsg struct {
	Elapsed time.Duration
	Limit   time.Duration
}

// FlashStepMsg reports completion of a single flash sub-command.
type FlashStepMsg struct {
	Command string
	Success bool
	Output  string
	Err     error
}

// PromptResultMsg carries the result of a user prompt.
type PromptResultMsg struct {
	Confirmed bool
}

// PreflightResultMsg carries the result of the preflight checklist.
type PreflightResultMsg struct {
	Passed bool
	Failed string // which item failed, if any
}

// PhaseCompleteMsg signals the entire phase finished.
type PhaseCompleteMsg struct {
	Err error
}

// CmdNotifyMsg is sent when a command is about to be executed (verbose mode).
type CmdNotifyMsg struct {
	Cmd string
}
