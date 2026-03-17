package exec

import (
	"context"
	"strings"
	"testing"
)

func TestDryRunner_SunxiFelVer(t *testing.T) {
	runner := NewDryRunner(nil)
	res, err := runner.Run(context.Background(), "sunxi-fel", "ver")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Stdout, "AWUSBFEX") {
		t.Errorf("expected AWUSBFEX in stdout, got: %q", res.Stdout)
	}
}

func TestDryRunner_FastbootGetVar(t *testing.T) {
	runner := NewDryRunner(nil)
	res, err := runner.Run(context.Background(), "fastboot", "getvar", "config")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Stderr, "config:") {
		t.Errorf("expected config: in stderr, got: %q", res.Stderr)
	}
}

func TestDryRunner_FastbootFlash(t *testing.T) {
	runner := NewDryRunner(nil)
	res, err := runner.Run(context.Background(), "fastboot", "flash", "toc1", "toc1.img")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Stderr, "OKAY") {
		t.Errorf("expected OKAY in stderr for flash command, got: %q", res.Stderr)
	}
}

func TestDryRunner_Override(t *testing.T) {
	runner := NewDryRunner(nil)
	runner.Overrides["sunxi-fel ver"] = &Result{
		Stdout:   "CUSTOM OVERRIDE",
		ExitCode: 0,
	}
	res, err := runner.Run(context.Background(), "sunxi-fel", "ver")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Stdout != "CUSTOM OVERRIDE" {
		t.Errorf("expected override stdout, got: %q", res.Stdout)
	}
}

func TestDryRunner_AptGet(t *testing.T) {
	runner := NewDryRunner(nil)
	res, err := runner.Run(context.Background(), "apt-get", "update", "-y")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got: %d", res.ExitCode)
	}
}

func TestDryRunner_FastbootDevices(t *testing.T) {
	runner := NewDryRunner(nil)
	res, err := runner.Run(context.Background(), "fastboot", "devices")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Stdout, "fastboot") {
		t.Errorf("expected 'fastboot' in devices output, got: %q", res.Stdout)
	}
}
