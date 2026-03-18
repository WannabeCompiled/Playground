package services

import (
	"dreame-root/internal/download"
	"dreame-root/internal/exec"
	"dreame-root/internal/logger"
	"dreame-root/internal/tui"
)

// Services is the dependency injection container passed to phase models.
// It holds all injectable dependencies, allowing phases to use either
// real or simulated implementations.
type Services struct {
	Runner     exec.CmdRunner
	Downloader download.Downloader
	Checker    tui.SystemChecker
	Logger     *logger.Logger
	DryRun     bool
	Verbose    bool
	CmdCh      chan string // receives command strings when Verbose=true
}
