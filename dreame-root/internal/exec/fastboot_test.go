package exec

import (
	"context"
	"testing"
)

func TestContainsOkay(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect bool
	}{
		{"standard OKAY", "OKAY [  0.123s]", true},
		{"lowercase okay at line start", "okay", true},
		{"mixed case at line start", "Okay", true},
		{"in stderr output", "target reported max download size of 536870912 bytes\nOKAY [  0.004s]", true},
		{"OKAY after space", "Sending 'toc1' OKAY [  0.500s]", true},
		{"no okay", "FAILED (remote: unknown command)", false},
		{"empty", "", false},
		{"just whitespace", "  \n  ", false},
		// New edge cases for tighter parsing
		{"okay embedded in word", "notokay", false},
		{"okay in error description", "the device is notokay for flashing", false},
		{"OKAY with leading spaces", "   OKAY [  0.004s]", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := containsOkay(tt.input)
			if got != tt.expect {
				t.Errorf("containsOkay(%q) = %v, want %v", tt.input, got, tt.expect)
			}
		})
	}
}

func TestContainsFailed(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect bool
	}{
		{"FAILED present", "FAILED (remote: unknown command)", true},
		{"lowercase", "failed", true},
		{"no failed", "OKAY [  0.123s]", false},
		{"empty", "", false},
		// New edge cases
		{"FAILED after space", "remote FAILED", true},
		{"failed embedded in word", "notfailed", false},
		{"FAILED with leading spaces", "   FAILED (error)", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := containsFailed(tt.input)
			if got != tt.expect {
				t.Errorf("containsFailed(%q) = %v, want %v", tt.input, got, tt.expect)
			}
		})
	}
}

func TestRunChecked_OkayAndFailed(t *testing.T) {
	// When output contains both OKAY and FAILED, FAILED must take precedence
	runner := NewPlaybackRunnerFromEntries([]RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"flash", "toc1", "toc1.img"},
			Stdout:   "",
			Stderr:   "OKAY [  0.004s]\nFAILED (remote: device error)",
			ExitCode: 1,
		},
	})

	fb := NewFastboot(runner, "/tmp")
	_, err := fb.RunChecked(context.Background(), "flash", "toc1", "toc1.img")
	if err == nil {
		t.Fatal("expected error when output contains both OKAY and FAILED")
	}
	if _, ok := err.(*FastbootError); !ok {
		t.Fatalf("expected FastbootError, got %T", err)
	}
}

func TestRunChecked_Success(t *testing.T) {
	runner := NewPlaybackRunnerFromEntries([]RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"flash", "toc1", "toc1.img"},
			Stdout:   "",
			Stderr:   "Sending 'toc1' (4096 KB)                          OKAY [  0.500s]\nWriting 'toc1'                                     OKAY [  1.234s]\nFinished. Total time: 1.734s",
			ExitCode: 0,
		},
	})

	fb := NewFastboot(runner, "/tmp")
	_, err := fb.RunChecked(context.Background(), "flash", "toc1", "toc1.img")
	if err != nil {
		t.Fatalf("expected success, got: %v", err)
	}
}

func TestRunChecked_NoOkay(t *testing.T) {
	runner := NewPlaybackRunnerFromEntries([]RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"oem", "dust", "abc123"},
			Stdout:   "",
			Stderr:   "some unexpected output without any status",
			ExitCode: 0,
		},
	})

	fb := NewFastboot(runner, "/tmp")
	_, err := fb.RunChecked(context.Background(), "oem", "dust", "abc123")
	if err == nil {
		t.Fatal("expected error when output contains no OKAY")
	}
}

func TestGetVar(t *testing.T) {
	tests := []struct {
		name     string
		varName  string
		stderr   string
		expected string
		wantErr  bool
	}{
		{
			name:     "standard config value",
			varName:  "config",
			stderr:   "config: 836064ae31f4806c844f708ab8398367\nFinished. Total time: 0.001s",
			expected: "836064ae31f4806c844f708ab8398367",
		},
		{
			name:     "dust version",
			varName:  "dustversion",
			stderr:   "dustversion: 2024.12.00\nFinished. Total time: 0.001s",
			expected: "2024.12.00",
		},
		{
			name:     "value with colons",
			varName:  "config",
			stderr:   "config: aa:bb:cc:dd\nFinished.",
			expected: "aa:bb:cc:dd",
		},
		{
			name:    "missing variable",
			varName: "config",
			stderr:  "Finished. Total time: 0.001s",
			wantErr: true,
		},
		{
			name:     "value with leading/trailing whitespace",
			varName:  "config",
			stderr:   "config:   836064ae31f4  \nFinished.",
			expected: "836064ae31f4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := NewPlaybackRunnerFromEntries([]RecordEntry{
				{
					Command:  "fastboot",
					Args:     []string{"getvar", tt.varName},
					Stderr:   tt.stderr,
					ExitCode: 0,
				},
			})

			fb := NewFastboot(runner, "/tmp")
			got, err := fb.GetVar(context.Background(), tt.varName)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.expected {
				t.Errorf("GetVar(%q) = %q, want %q", tt.varName, got, tt.expected)
			}
		})
	}
}

func TestDevices_MultipleDevices(t *testing.T) {
	runner := NewPlaybackRunnerFromEntries([]RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"devices"},
			Stdout:   "ABC123\tAndroid Fastboot\nDEF456\tAndroid Fastboot\n",
			ExitCode: 0,
		},
	})

	fb := NewFastboot(runner, "/tmp")
	_, err := fb.Devices(context.Background())
	if err == nil {
		t.Fatal("expected error for multiple devices")
	}
}

func TestDevices_SingleDevice(t *testing.T) {
	runner := NewPlaybackRunnerFromEntries([]RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"devices"},
			Stdout:   "ABC123\tAndroid Fastboot\n",
			ExitCode: 0,
		},
	})

	fb := NewFastboot(runner, "/tmp")
	found, err := fb.Devices(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !found {
		t.Error("expected device to be found")
	}
}

func TestDevices_NoDevices(t *testing.T) {
	runner := NewPlaybackRunnerFromEntries([]RecordEntry{
		{
			Command:  "fastboot",
			Args:     []string{"devices"},
			Stdout:   "",
			ExitCode: 0,
		},
	})

	fb := NewFastboot(runner, "/tmp")
	found, err := fb.Devices(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if found {
		t.Error("expected no device found")
	}
}
