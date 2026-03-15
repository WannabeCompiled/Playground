package tui

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// SystemChecker abstracts OS-level safety checks for testability.
type SystemChecker interface {
	RequireRoot() error
	DetectVM() string
	DetectEphemeralFS(path string) string
	CheckUSBControllers() error
}

// RealSystemChecker is the production implementation that checks real system state.
type RealSystemChecker struct{}

func (RealSystemChecker) RequireRoot() error          { return RequireRoot() }
func (RealSystemChecker) DetectVM() string             { return DetectVM() }
func (RealSystemChecker) DetectEphemeralFS(p string) string { return DetectEphemeralFS(p) }
func (RealSystemChecker) CheckUSBControllers() error   { return CheckUSBControllers() }

// RequireRoot checks that the process is running as root (uid 0).
func RequireRoot() error {
	if os.Getuid() != 0 {
		return fmt.Errorf("this tool must be run as root (needed for USB device access). Use: sudo ./dreame-root ...")
	}
	return nil
}

// DetectVM checks if running inside a virtual machine.
// Returns a warning message if VM is detected, empty string if not.
func DetectVM() string {
	out, err := exec.Command("systemd-detect-virt").Output()
	if err == nil {
		result := strings.TrimSpace(string(out))
		if result != "none" && result != "" {
			return fmt.Sprintf("VM detected (%s). USB passthrough in VMs causes timing issues with FEL/fastboot. Use native hardware.", result)
		}
	}

	data, err := os.ReadFile("/proc/cpuinfo")
	if err == nil && strings.Contains(string(data), "hypervisor") {
		return "Hypervisor CPU flag detected. USB passthrough in VMs causes timing issues. Use native hardware."
	}

	return ""
}

// DetectEphemeralFS checks if the given path is on a tmpfs/ramfs filesystem.
// Returns a warning message if ephemeral storage is detected, empty string if not.
func DetectEphemeralFS(path string) string {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return ""
	}
	defer f.Close()

	// Find the longest matching mount point for the given path.
	var bestMount string
	var bestFsType string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		mountPoint := fields[1]
		fsType := fields[2]
		if strings.HasPrefix(path, mountPoint) && len(mountPoint) > len(bestMount) {
			bestMount = mountPoint
			bestFsType = fsType
		}
	}

	if bestFsType == "tmpfs" || bestFsType == "ramfs" || bestFsType == "overlay" {
		return fmt.Sprintf(
			"Workspace is on %s (%s) — ALL DATA WILL BE LOST ON REBOOT.\n"+
				"  This is a Debian Live / RAM-based filesystem.\n"+
				"  Use --workspace /mnt/<usb-drive>/dreame-workspace to store data on a persistent drive.\n"+
				"  Or run: dreame-root snapshot /mnt/<usb-drive>/ before shutting down.",
			bestFsType, bestMount)
	}

	return ""
}

// CheckUSBControllers verifies USB controllers are available.
func CheckUSBControllers() error {
	entries, err := os.ReadDir("/sys/bus/usb/devices")
	if err != nil {
		return fmt.Errorf("cannot read /sys/bus/usb/devices: %w (USB subsystem not available)", err)
	}
	if len(entries) == 0 {
		return fmt.Errorf("no USB devices found in /sys/bus/usb/devices")
	}
	return nil
}
