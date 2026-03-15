package logger

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fatih/color"
)

// Logger writes to both terminal (with colors) and a timestamped log file.
type Logger struct {
	mu      sync.Mutex
	logFile *os.File
	writer  io.Writer
}

// New creates a logger that tees to stdout and a timestamped log file in logsDir.
func New(logsDir string) (*Logger, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}

	filename := time.Now().Format("2006-01-02T15-04-05") + ".log"
	f, err := os.Create(filepath.Join(logsDir, filename))
	if err != nil {
		return nil, fmt.Errorf("create log file: %w", err)
	}

	return &Logger{
		logFile: f,
		writer:  io.MultiWriter(os.Stdout, f),
	}, nil
}

// Close closes the underlying log file.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.logFile != nil {
		return l.logFile.Close()
	}
	return nil
}

// Log writes a timestamped message to both terminal and log file.
func (l *Logger) Log(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)
	msg := fmt.Sprintf(format, args...)
	// Write plain text to log file
	fmt.Fprintf(l.logFile, "[%s] %s\n", ts, msg)
	// Write timestamped to terminal
	fmt.Fprintf(os.Stdout, "[%s] %s\n", ts, msg)
}

// LogExec logs a command execution with full details.
func (l *Logger) LogExec(cmd string, args []string, exitCode int, duration time.Duration, stdout, stderr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)

	entry := fmt.Sprintf("EXEC cmd=%s args=%v exit=%d duration=%s\nSTDOUT: %s\nSTDERR: %s",
		cmd, args, exitCode, duration.Round(time.Millisecond), stdout, stderr)

	fmt.Fprintf(l.logFile, "[%s] %s\n", ts, entry)

	// Terminal gets a shorter version
	statusColor := color.New(color.FgGreen)
	if exitCode != 0 {
		statusColor = color.New(color.FgRed)
	}
	fmt.Fprintf(os.Stdout, "[%s] EXEC: %s %v → ", ts, cmd, args)
	statusColor.Fprintf(os.Stdout, "exit=%d", exitCode)
	fmt.Fprintf(os.Stdout, " (%s)\n", duration.Round(time.Millisecond))
}

// LogFile returns the path to the current log file.
func (l *Logger) LogFile() string {
	if l.logFile != nil {
		return l.logFile.Name()
	}
	return ""
}
