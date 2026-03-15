package ui

import (
	"io"

	"github.com/schollz/progressbar/v3"
)

// NewProgressBar creates a progress bar for downloads.
func NewProgressBar(total int64, description string) *progressbar.ProgressBar {
	return progressbar.DefaultBytes(total, description)
}

// NewProgressReader wraps a reader with a progress bar.
func NewProgressReader(r io.Reader, total int64, description string) io.Reader {
	bar := NewProgressBar(total, description)
	return io.TeeReader(r, bar)
}
