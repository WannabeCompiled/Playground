package ui

import (
	"fmt"

	"github.com/fatih/color"
)

var (
	infoColor    = color.New(color.FgCyan)
	warnColor    = color.New(color.FgYellow)
	errorColor   = color.New(color.FgRed, color.Bold)
	successColor = color.New(color.FgGreen)
	headerColor  = color.New(color.FgWhite, color.Bold)
	stepColor    = color.New(color.FgCyan, color.Bold)
)

// Info prints an informational message in cyan.
func Info(format string, args ...any) {
	infoColor.Printf("ℹ "+format+"\n", args...)
}

// Warn prints a warning message in yellow.
func Warn(format string, args ...any) {
	warnColor.Printf("⚠ "+format+"\n", args...)
}

// Error prints an error message in bold red.
func Error(format string, args ...any) {
	errorColor.Printf("✖ "+format+"\n", args...)
}

// Success prints a success message in green.
func Success(format string, args ...any) {
	successColor.Printf("✔ "+format+"\n", args...)
}

// Header prints a header in bold white.
func Header(format string, args ...any) {
	fmt.Println()
	headerColor.Printf("═══ "+format+" ═══\n", args...)
	fmt.Println()
}

// Banner prints a large phase banner.
func Banner(title string) {
	border := "╔══════════════════════════════════════════════════════════╗"
	bottom := "╚══════════════════════════════════════════════════════════╝"
	fmt.Println()
	headerColor.Println(border)
	headerColor.Printf("║  %-56s║\n", title)
	headerColor.Println(bottom)
	fmt.Println()
}

// Step prints a numbered step indicator.
func Step(current, total int, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	stepColor.Printf("[%d/%d] ", current, total)
	fmt.Println(msg)
}
