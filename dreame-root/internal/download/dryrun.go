package download

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"time"

	"dreame-root/internal/logger"
)

// DryDownloader simulates downloads by creating small placeholder files.
// This allows downstream code (os.Stat checks, file reads) to work without
// actual HTTP requests.
// When Slow is true, operations sleep briefly so the TUI spinner is visible
// during dry-run walkthroughs.
type DryDownloader struct {
	Log  *logger.Logger
	Slow bool
}

// NewDryDownloader creates a dry-run downloader.
func NewDryDownloader(log *logger.Logger) *DryDownloader {
	return &DryDownloader{Log: log}
}

func (d *DryDownloader) File(ctx context.Context, url, destPath string, minSize, maxSize int64, progress io.Writer) error {
	if d.Log != nil {
		d.Log.Log("[DRY] download %s → %s", url, destPath)
	}
	if d.Slow {
		time.Sleep(500 * time.Millisecond)
	}
	os.MkdirAll(filepath.Dir(destPath), 0o755)
	return os.WriteFile(destPath, []byte("[dry-run placeholder for "+url+"]"), 0o644)
}

func (d *DryDownloader) ExtractTarGz(ctx context.Context, url, destDir string, progress io.Writer) error {
	if d.Log != nil {
		d.Log.Log("[DRY] extract %s → %s", url, destDir)
	}
	if d.Slow {
		time.Sleep(500 * time.Millisecond)
	}
	os.MkdirAll(destDir, 0o755)
	// Create placeholder files that the stage1 download would produce
	placeholders := []string{"fsbl_ddr4.bin", "payload.bin"}
	for _, name := range placeholders {
		path := filepath.Join(destDir, name)
		if err := os.WriteFile(path, []byte("[dry-run "+name+"]"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (d *DryDownloader) FileExists(path string, minSize, maxSize int64) bool {
	// In dry-run mode, check if file exists but ignore size constraints
	// (placeholder files are tiny)
	_, err := os.Stat(path)
	return err == nil
}
