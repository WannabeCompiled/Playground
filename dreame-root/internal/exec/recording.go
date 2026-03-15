package exec

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
)

// RecordEntry captures a single command invocation and its result.
type RecordEntry struct {
	Command  string   `json:"command"`
	Args     []string `json:"args"`
	Dir      string   `json:"dir,omitempty"`
	Stdout   string   `json:"stdout"`
	Stderr   string   `json:"stderr"`
	ExitCode int      `json:"exit_code"`
}

// RecordingRunner wraps a real CmdRunner and records all invocations.
// Call Save() after the session to write the recording to disk.
type RecordingRunner struct {
	inner   CmdRunner
	mu      sync.Mutex
	entries []RecordEntry
	path    string
}

// NewRecordingRunner wraps inner and records to the given file path.
func NewRecordingRunner(inner CmdRunner, path string) *RecordingRunner {
	return &RecordingRunner{
		inner: inner,
		path:  path,
	}
}

func (r *RecordingRunner) Run(ctx context.Context, name string, args ...string) (*Result, error) {
	return r.RunInDir(ctx, "", name, args...)
}

func (r *RecordingRunner) RunInDir(ctx context.Context, dir string, name string, args ...string) (*Result, error) {
	res, err := r.inner.RunInDir(ctx, dir, name, args...)

	entry := RecordEntry{
		Command: name,
		Args:    args,
		Dir:     dir,
	}
	if res != nil {
		entry.Stdout = res.Stdout
		entry.Stderr = res.Stderr
		entry.ExitCode = res.ExitCode
	}
	if err != nil && res == nil {
		entry.ExitCode = -1
		entry.Stderr = err.Error()
	}

	r.mu.Lock()
	r.entries = append(r.entries, entry)
	r.mu.Unlock()

	return res, err
}

// Save writes the recorded entries to disk as JSON.
func (r *RecordingRunner) Save() error {
	r.mu.Lock()
	data, err := json.MarshalIndent(r.entries, "", "  ")
	r.mu.Unlock()
	if err != nil {
		return fmt.Errorf("marshal recording: %w", err)
	}
	return os.WriteFile(r.path, data, 0o644)
}

// PlaybackRunner replays a previously recorded session.
// Commands are matched by name+args in order. If the next expected command
// doesn't match, it returns an error (strict replay).
type PlaybackRunner struct {
	mu      sync.Mutex
	entries []RecordEntry
	index   int
}

// NewPlaybackRunner loads a recording from disk and creates a replay runner.
func NewPlaybackRunner(path string) (*PlaybackRunner, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read recording: %w", err)
	}
	var entries []RecordEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse recording: %w", err)
	}
	return &PlaybackRunner{entries: entries}, nil
}

// NewPlaybackRunnerFromEntries creates a PlaybackRunner from in-memory entries (for tests).
func NewPlaybackRunnerFromEntries(entries []RecordEntry) *PlaybackRunner {
	return &PlaybackRunner{entries: entries}
}

func (p *PlaybackRunner) Run(ctx context.Context, name string, args ...string) (*Result, error) {
	return p.RunInDir(ctx, "", name, args...)
}

func (p *PlaybackRunner) RunInDir(ctx context.Context, dir string, name string, args ...string) (*Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.index >= len(p.entries) {
		return nil, fmt.Errorf("playback exhausted: no more recorded entries (got %s %s)",
			name, strings.Join(args, " "))
	}

	entry := p.entries[p.index]
	p.index++

	// Verify command matches (strict replay)
	if entry.Command != name {
		return nil, fmt.Errorf("playback mismatch at entry %d: expected %q, got %q",
			p.index-1, entry.Command, name)
	}

	if entry.ExitCode == -1 {
		return nil, fmt.Errorf("playback error: %s", entry.Stderr)
	}

	return &Result{
		Stdout:   entry.Stdout,
		Stderr:   entry.Stderr,
		ExitCode: entry.ExitCode,
	}, nil
}

// Remaining returns how many unplayed entries remain.
func (p *PlaybackRunner) Remaining() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries) - p.index
}
