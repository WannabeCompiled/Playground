package exec

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// FEL provides sunxi-fel specific operations.
type FEL struct {
	runner CmdRunner

	// OnStatus is called with status messages during operations.
	// In TUI mode, this sends messages via tea.Program.Send().
	// If nil, status messages are silently dropped.
	OnStatus func(string)
}

// NewFEL creates a FEL runner.
func NewFEL(runner CmdRunner) *FEL {
	return &FEL{runner: runner}
}

func (f *FEL) status(msg string) {
	if f.OnStatus != nil {
		f.OnStatus(msg)
	}
}

// Verify runs "sunxi-fel ver" and checks for a successful response.
func (f *FEL) Verify(ctx context.Context) error {
	res, err := f.runner.Run(ctx, "sunxi-fel", "ver")
	if err != nil {
		return fmt.Errorf("sunxi-fel ver: %w (is the device in FEL mode and USB connected?)", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("sunxi-fel ver failed (exit %d): %s", res.ExitCode, res.Stderr)
	}

	combined := res.Stdout + res.Stderr
	if !strings.Contains(strings.ToUpper(combined), "AWUSBFEX") {
		return fmt.Errorf("sunxi-fel ver returned unexpected output: %s", combined)
	}

	return nil
}

// Write pushes data to the device at the given address.
func (f *FEL) Write(ctx context.Context, addr string, filePath string) error {
	res, err := f.runner.Run(ctx, "sunxi-fel", "write", addr, filePath)
	if err != nil {
		return fmt.Errorf("sunxi-fel write %s %s: %w", addr, filePath, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("sunxi-fel write failed (exit %d): %s", res.ExitCode, res.Stderr)
	}
	return nil
}

// Exe executes code at the given address on the device.
func (f *FEL) Exe(ctx context.Context, addr string) error {
	res, err := f.runner.Run(ctx, "sunxi-fel", "exe", addr)
	if err != nil {
		return fmt.Errorf("sunxi-fel exe %s: %w", addr, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("sunxi-fel exe failed (exit %d): %s", res.ExitCode, res.Stderr)
	}
	return nil
}

// BootToFastboot orchestrates the full FEL→fastboot sequence:
// write fsbl, exe fsbl, sleep 5s, write payload, exe payload,
// then poll fastboot devices for up to 15 seconds.
func (f *FEL) BootToFastboot(ctx context.Context, fsblPath, payloadPath string, fb *Fastboot) error {
	f.status("Writing FSBL...")
	if err := f.Write(ctx, "0x28000", fsblPath); err != nil {
		return fmt.Errorf("write fsbl: %w", err)
	}

	f.status("Executing FSBL...")
	if err := f.Exe(ctx, "0x28000"); err != nil {
		return fmt.Errorf("exe fsbl: %w", err)
	}

	f.status("Waiting 5 seconds for FSBL initialization...")
	select {
	case <-time.After(5 * time.Second):
	case <-ctx.Done():
		return ctx.Err()
	}

	f.status("Writing payload...")
	if err := f.Write(ctx, "0x4a000000", payloadPath); err != nil {
		return fmt.Errorf("write payload: %w", err)
	}

	f.status("Executing payload...")
	if err := f.Exe(ctx, "0x4a000000"); err != nil {
		return fmt.Errorf("exe payload: %w", err)
	}

	// Poll for fastboot device — 30s is generous but some hardware
	// takes longer to initialize after payload execution
	f.status("Waiting for fastboot device...")
	deadline := time.After(30 * time.Second)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-deadline:
			return fmt.Errorf("timeout waiting for fastboot device (30s)")
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			found, err := fb.Devices(ctx)
			if err != nil {
				continue // device might not be ready yet
			}
			if found {
				f.status("Fastboot device detected!")
				return nil
			}
		}
	}
}
