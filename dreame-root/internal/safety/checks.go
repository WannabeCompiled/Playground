package safety

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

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
	// Check systemd-detect-virt
	out, err := exec.Command("systemd-detect-virt").Output()
	if err == nil {
		result := strings.TrimSpace(string(out))
		if result != "none" && result != "" {
			return fmt.Sprintf("VM detected (%s). USB passthrough in VMs causes timing issues with FEL/fastboot. Use native hardware.", result)
		}
	}

	// Check /proc/cpuinfo for hypervisor flag
	data, err := os.ReadFile("/proc/cpuinfo")
	if err == nil && strings.Contains(string(data), "hypervisor") {
		return "Hypervisor CPU flag detected. USB passthrough in VMs causes timing issues. Use native hardware."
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
