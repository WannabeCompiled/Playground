package exec

import (
	"testing"
)

func TestContainsOkay(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect bool
	}{
		{"standard OKAY", "OKAY [  0.123s]", true},
		{"lowercase", "okay", true},
		{"mixed case", "Okay", true},
		{"in stderr output", "target reported max download size of 536870912 bytes\nOKAY [  0.004s]", true},
		{"no okay", "FAILED (remote: unknown command)", false},
		{"empty", "", false},
		{"just whitespace", "  \n  ", false},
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
