package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger writes to a timestamped log file only.
// In TUI mode, stdout is owned by Bubbletea — all user-visible
// information is delivered via tea.Msg, not the logger.
type Logger struct {
	mu      sync.Mutex
	logFile *os.File
}

// New creates a logger writing to a timestamped log file in logsDir.
func New(logsDir string) (*Logger, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}

	filename := time.Now().Format("2006-01-02T15-04-05") + ".log"
	f, err := os.Create(filepath.Join(logsDir, filename))
	if err != nil {
		return nil, fmt.Errorf("create log file: %w", err)
	}

	return &Logger{logFile: f}, nil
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

// Log writes a timestamped message to the log file.
func (l *Logger) Log(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(l.logFile, "[%s] %s\n", ts, msg)
}

// LogExec logs a command execution with full details to the log file.
func (l *Logger) LogExec(cmd string, args []string, exitCode int, duration time.Duration, stdout, stderr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)

	entry := fmt.Sprintf("EXEC cmd=%s args=%v exit=%d duration=%s\nSTDOUT: %s\nSTDERR: %s",
		cmd, args, exitCode, duration.Round(time.Millisecond), stdout, stderr)

	fmt.Fprintf(l.logFile, "[%s] %s\n", ts, entry)
}

// LogFile returns the path to the current log file.
func (l *Logger) LogFile() string {
	if l.logFile != nil {
		return l.logFile.Name()
	}
	return ""
}
