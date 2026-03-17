package download

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// Downloader abstracts file download and extraction operations.
type Downloader interface {
	File(ctx context.Context, url, destPath string, minSize, maxSize int64, progress io.Writer) error
	ExtractTarGz(ctx context.Context, url, destDir string, progress io.Writer) error
	FileExists(path string, minSize, maxSize int64) bool
}

// HTTPDownloader is the production implementation using real HTTP downloads.
type HTTPDownloader struct{}

// NewHTTPDownloader creates a real HTTP downloader.
func NewHTTPDownloader() *HTTPDownloader {
	return &HTTPDownloader{}
}

// File downloads a URL to the given destination path.
// Writes to a temp file first, then renames on success.
// If minSize/maxSize are > 0, the downloaded size is validated.
// If progress is non-nil, download bytes are also written to it for
// external progress reporting (e.g., via tea.Program.Send).
func (d *HTTPDownloader) File(ctx context.Context, url, destPath string, minSize, maxSize int64, progress io.Writer) error {
	return downloadFile(ctx, url, destPath, minSize, maxSize, progress)
}

// ExtractTarGz downloads a tar.gz URL and extracts it to destDir.
// If progress is non-nil, download bytes are written to it.
func (d *HTTPDownloader) ExtractTarGz(ctx context.Context, url, destDir string, progress io.Writer) error {
	return extractTarGz(ctx, url, destDir, progress)
}

// FileExists checks if a file exists and optionally validates its size range.
func (d *HTTPDownloader) FileExists(path string, minSize, maxSize int64) bool {
	return fileExists(path, minSize, maxSize)
}

// Standalone functions preserved for backward compatibility with existing callers.

// File downloads a URL to the given destination path.
func File(ctx context.Context, url, destPath string, minSize, maxSize int64, progress io.Writer) error {
	return downloadFile(ctx, url, destPath, minSize, maxSize, progress)
}

// ExtractTarGz downloads a tar.gz URL and extracts it to destDir.
func ExtractTarGz(ctx context.Context, url, destDir string, progress io.Writer) error {
	return extractTarGz(ctx, url, destDir, progress)
}

// FileExists checks if a file exists and optionally validates its size range.
func FileExists(path string, minSize, maxSize int64) bool {
	return fileExists(path, minSize, maxSize)
}

// Internal implementations.

func downloadFile(ctx context.Context, url, destPath string, minSize, maxSize int64, progress io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}

	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, "download-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name()) // clean up on failure; no-op if renamed
	}()

	var dst io.Writer = tmp
	if progress != nil {
		dst = io.MultiWriter(tmp, progress)
	}

	written, err := io.Copy(dst, resp.Body)
	if err != nil {
		return fmt.Errorf("write download: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if minSize > 0 && written < minSize {
		return fmt.Errorf("downloaded file too small: %d bytes (expected >= %d)", written, minSize)
	}
	if maxSize > 0 && written > maxSize {
		return fmt.Errorf("downloaded file too large: %d bytes (expected <= %d)", written, maxSize)
	}

	if err := os.Rename(tmp.Name(), destPath); err != nil {
		return fmt.Errorf("rename download: %w", err)
	}

	return nil
}

func extractTarGz(ctx context.Context, url, destDir string, progress io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}

	var reader io.Reader = resp.Body
	if progress != nil {
		reader = io.TeeReader(resp.Body, progress)
	}

	gz, err := gzip.NewReader(reader)
	if err != nil {
		return fmt.Errorf("gzip reader: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar read: %w", err)
		}

		target := filepath.Join(destDir, filepath.Base(header.Name))

		switch header.Typeflag {
		case tar.TypeReg:
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return fmt.Errorf("create %s: %w", target, err)
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return fmt.Errorf("write %s: %w", target, err)
			}
			if err := f.Close(); err != nil {
				return fmt.Errorf("close %s: %w", target, err)
			}
		case tar.TypeDir:
			// we extract flat, skip directories
		}
	}

	return nil
}

func fileExists(path string, minSize, maxSize int64) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if minSize > 0 && info.Size() < minSize {
		return false
	}
	if maxSize > 0 && info.Size() > maxSize {
		return false
	}
	return true
}
