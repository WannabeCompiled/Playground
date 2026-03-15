package tui

import "charm.land/lipgloss/v2"

// Colors used throughout the TUI.
var (
	ColorCyan    = lipgloss.Color("#00BFFF")
	ColorYellow  = lipgloss.Color("#FFD700")
	ColorRed     = lipgloss.Color("#FF4444")
	ColorGreen   = lipgloss.Color("#00FF7F")
	ColorWhite   = lipgloss.Color("#FAFAFA")
	ColorDim     = lipgloss.Color("#888888")
	ColorDanger  = lipgloss.Color("#FF0000")
	ColorWarning = lipgloss.Color("#FFA500")
)

// Text styles.
var (
	StyleInfo    = lipgloss.NewStyle().Foreground(ColorCyan)
	StyleWarn    = lipgloss.NewStyle().Foreground(ColorYellow)
	StyleError   = lipgloss.NewStyle().Foreground(ColorRed).Bold(true)
	StyleSuccess = lipgloss.NewStyle().Foreground(ColorGreen)
	StyleDim     = lipgloss.NewStyle().Foreground(ColorDim)
	StyleBold    = lipgloss.NewStyle().Bold(true).Foreground(ColorWhite)
)

// Step indicator style: bold cyan "[3/10]".
var StyleStep = lipgloss.NewStyle().Bold(true).Foreground(ColorCyan)

// Banner renders a large phase header with double-line border.
var StyleBanner = lipgloss.NewStyle().
	Bold(true).
	Foreground(ColorWhite).
	Border(lipgloss.DoubleBorder()).
	BorderForeground(ColorCyan).
	Padding(0, 2).
	Width(60).
	AlignHorizontal(lipgloss.Center)

// Danger zone box for flash confirmation.
var StyleDangerBox = lipgloss.NewStyle().
	Bold(true).
	Foreground(ColorDanger).
	Border(lipgloss.ThickBorder()).
	BorderForeground(ColorDanger).
	Padding(1, 2).
	Width(60)

// Instructions box for multi-line text blocks.
var StyleInstructionBox = lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	BorderForeground(ColorDim).
	Padding(1, 2)

// Timer styles with color progression.
var (
	StyleTimerNormal = lipgloss.NewStyle().Foreground(ColorWhite)
	StyleTimerWarn   = lipgloss.NewStyle().Bold(true).Foreground(ColorYellow)
	StyleTimerCrit   = lipgloss.NewStyle().Bold(true).Foreground(ColorRed)
)

// Status indicators.
const (
	IconCheck   = "✔"
	IconCross   = "✖"
	IconWarning = "⚠"
	IconInfo    = "ℹ"
	IconArrow   = "→"
)
