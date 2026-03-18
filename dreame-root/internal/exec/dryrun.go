package exec

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dreame-root/internal/logger"
)

// DryRunner simulates command execution without running real subprocesses.
// It logs what it would do and returns canned responses appropriate for
// each command. Tests can override responses via the Overrides map.
// When Slow is true, Run sleeps for the simulated Duration so the TUI
// spinner is visible during dry-run walkthroughs.
type DryRunner struct {
	Log       *logger.Logger
	Overrides map[string]*Result
	Slow      bool
}

// NewDryRunner creates a DryRunner with sensible defaults.
func NewDryRunner(log *logger.Logger) *DryRunner {
	return &DryRunner{
		Log:       log,
		Overrides: make(map[string]*Result),
	}
}

func (d *DryRunner) Run(ctx context.Context, name string, args ...string) (*Result, error) {
	return d.RunInDir(ctx, "", name, args...)
}

func (d *DryRunner) RunInDir(ctx context.Context, dir string, name string, args ...string) (*Result, error) {
	key := name + " " + strings.Join(args, " ")

	if d.Log != nil {
		d.Log.LogExec("[DRY] "+name, args, 0, 0, "[simulated]", "")
	}

	if r, ok := d.Overrides[key]; ok {
		if d.Slow {
			time.Sleep(r.Duration)
		}
		return r, nil
	}

	result := d.defaultResult(name, args)
	if d.Slow {
		time.Sleep(result.Duration)
	}
	return result, nil
}

func (d *DryRunner) defaultResult(name string, args []string) *Result {
	joined := strings.Join(args, " ")

	switch name {
	case "sunxi-fel":
		if len(args) > 0 && (args[0] == "ver" || args[0] == "--version") {
			return &Result{
				Stdout:   "AWUSBFEX soc=00001886(T527) 00000001 ver=0001 44 08 scratchpad=0x00047e00 00000000 00000000",
				ExitCode: 0,
				Duration: 50 * time.Millisecond,
			}
		}
		// write/exe commands
		return &Result{ExitCode: 0, Duration: 100 * time.Millisecond}

	case "fastboot":
		if len(args) == 0 {
			return &Result{ExitCode: 0}
		}
		switch args[0] {
		case "getvar":
			if len(args) > 1 {
				switch args[1] {
				case "config":
					return &Result{
						Stderr:   fmt.Sprintf("config: dryrun-config-value\nFinished. Total time: 0.001s"),
						ExitCode: 0,
						Duration: 50 * time.Millisecond,
					}
				case "dustversion":
					return &Result{
						Stderr:   "dustversion: 2025.03.0\nFinished. Total time: 0.001s",
						ExitCode: 0,
						Duration: 50 * time.Millisecond,
					}
				}
			}
			return &Result{Stderr: fmt.Sprintf("%s: dry-run-value\n", args[1]), ExitCode: 0}
		case "devices":
			return &Result{
				Stdout:   "DRYRUN0001\tfastboot",
				ExitCode: 0,
				Duration: 50 * time.Millisecond,
			}
		case "get_staged":
			// Simulate a successful get_staged — caller will check file existence
			return &Result{
				Stdout:   "OKAY",
				ExitCode: 0,
				Duration: 2 * time.Second,
			}
		case "reboot":
			return &Result{ExitCode: 0, Duration: 100 * time.Millisecond}
		default:
			// oem, flash, etc. — return OKAY
			return &Result{
				Stderr:   fmt.Sprintf("OKAY [  0.001s]\nFinished. Total time: 0.001s"),
				ExitCode: 0,
				Duration: 200 * time.Millisecond,
			}
		}

	case "apt-get":
		return &Result{
			Stdout:   "[dry-run] " + joined,
			ExitCode: 0,
			Duration: 100 * time.Millisecond,
		}

	case "udevadm":
		return &Result{ExitCode: 0, Duration: 50 * time.Millisecond}

	case "zip":
		return &Result{ExitCode: 0, Duration: 100 * time.Millisecond}

	case "systemd-detect-virt":
		return &Result{Stdout: "none\n", ExitCode: 0}
	}

	// Unknown command — succeed with empty output
	return &Result{
		Stdout:   "[dry-run] " + name + " " + joined,
		ExitCode: 0,
		Duration: 10 * time.Millisecond,
	}
}
