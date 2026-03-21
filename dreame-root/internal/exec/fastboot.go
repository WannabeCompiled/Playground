package exec

import (
	"context"
	"fmt"
	"strings"
)

// FastbootError is returned when a fastboot command fails to return OKAY.
type FastbootError struct {
	Command string
	Output  string
}

func (e *FastbootError) Error() string {
	return fmt.Sprintf("fastboot command failed: %s\nOutput:\n%s",
		e.Command, e.Output)
}

// Fastboot provides fastboot-specific operations with safety checks.
type Fastboot struct {
	runner CmdRunner
	dir    string // working directory for file-relative commands
}

// NewFastboot creates a Fastboot runner.
func NewFastboot(runner CmdRunner, workDir string) *Fastboot {
	return &Fastboot{runner: runner, dir: workDir}
}

// RunChecked executes a fastboot command and verifies the output contains "OKAY".
// Fastboot prints most output to stderr, so both streams are checked.
func (f *Fastboot) RunChecked(ctx context.Context, args ...string) (*Result, error) {
	res, err := f.runner.RunInDir(ctx, f.dir, "fastboot", args...)
	if err != nil {
		return nil, fmt.Errorf("fastboot %s: %w", strings.Join(args, " "), err)
	}

	combined := res.Stdout + "\n" + res.Stderr
	if res.ExitCode != 0 || containsFailed(combined) || !containsOkay(combined) {
		return res, &FastbootError{
			Command: "fastboot " + strings.Join(args, " "),
			Output:  strings.TrimSpace(combined),
		}
	}

	return res, nil
}

// RunUnchecked executes a fastboot command without checking for OKAY.
// Used for commands like "fastboot devices" that don't return OKAY.
func (f *Fastboot) RunUnchecked(ctx context.Context, args ...string) (*Result, error) {
	res, err := f.runner.RunInDir(ctx, f.dir, "fastboot", args...)
	if err != nil {
		return nil, fmt.Errorf("fastboot %s: %w", strings.Join(args, " "), err)
	}
	return res, nil
}

// GetVar runs "fastboot getvar <name>" and returns the value.
func (f *Fastboot) GetVar(ctx context.Context, name string) (string, error) {
	res, err := f.runner.RunInDir(ctx, f.dir, "fastboot", "getvar", name)
	if err != nil {
		return "", fmt.Errorf("fastboot getvar %s: %w", name, err)
	}

	// fastboot prints getvar results to stderr in format: "name: value"
	combined := res.Stdout + "\n" + res.Stderr
	for _, line := range strings.Split(combined, "\n") {
		line = strings.TrimSpace(line)
		prefix := name + ":"
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix)), nil
		}
	}

	return "", fmt.Errorf("could not parse %s value from output: %s", name, combined)
}

// GetStaged runs "fastboot get_staged <outputPath>" to download data from the device.
func (f *Fastboot) GetStaged(ctx context.Context, outputPath string) (*Result, error) {
	res, err := f.runner.RunInDir(ctx, f.dir, "fastboot", "get_staged", outputPath)
	if err != nil {
		return nil, fmt.Errorf("fastboot get_staged: %w", err)
	}
	if res.ExitCode != 0 {
		return res, &FastbootError{
			Command: "fastboot get_staged " + outputPath,
			Output:  res.Stdout + "\n" + res.Stderr,
		}
	}
	return res, nil
}

// Reboot sends the reboot command.
func (f *Fastboot) Reboot(ctx context.Context) error {
	res, err := f.runner.RunInDir(ctx, f.dir, "fastboot", "reboot")
	if err != nil {
		return fmt.Errorf("fastboot reboot: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("fastboot reboot failed: %s", res.Stderr)
	}
	return nil
}

// Devices runs "fastboot devices" and returns true if exactly one device is found.
// Returns an error if multiple fastboot devices are detected (would flash wrong device).
func (f *Fastboot) Devices(ctx context.Context) (bool, error) {
	res, err := f.runner.RunInDir(ctx, f.dir, "fastboot", "devices")
	if err != nil {
		return false, fmt.Errorf("fastboot devices: %w", err)
	}
	combined := strings.TrimSpace(res.Stdout + res.Stderr)
	if combined == "" {
		return false, nil
	}

	// Count fastboot device lines (format: "<serial>\tfastboot" or "<serial> Android Fastboot")
	deviceCount := 0
	for _, line := range strings.Split(combined, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && (strings.Contains(line, "fastboot") || strings.Contains(line, "Android Fastboot")) {
			deviceCount++
		}
	}

	if deviceCount > 1 {
		return false, fmt.Errorf("multiple fastboot devices detected (%d). "+
			"Disconnect all other Android/fastboot devices before proceeding — "+
			"flashing the wrong device would be catastrophic", deviceCount)
	}

	return deviceCount == 1, nil
}

// containsOkay checks for "OKAY" as a distinct token in fastboot output.
// Fastboot prints lines like "OKAY [  0.123s]" — we match OKAY that is NOT
// embedded inside another word (to avoid false positives from error messages
// that happen to contain "okay" in descriptive text).
func containsOkay(s string) bool {
	upper := strings.ToUpper(s)
	for _, line := range strings.Split(upper, "\n") {
		line = strings.TrimSpace(line)
		// Match "OKAY" at start of line (standard fastboot success format)
		if strings.HasPrefix(line, "OKAY") {
			return true
		}
		// Also match "... OKAY" where OKAY follows a space (some fastboot variants)
		if strings.Contains(line, " OKAY") {
			return true
		}
	}
	return false
}

// containsFailed checks for "FAILED" as a distinct token in fastboot output.
func containsFailed(s string) bool {
	upper := strings.ToUpper(s)
	for _, line := range strings.Split(upper, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "FAILED") || strings.Contains(line, " FAILED") {
			return true
		}
	}
	return false
}
