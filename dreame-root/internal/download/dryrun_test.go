package download

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDryDownloader_File(t *testing.T) {
	dl := NewDryDownloader(nil)
	tmpDir := t.TempDir()
	dest := filepath.Join(tmpDir, "test-file.bin")

	err := dl.File(context.Background(), "https://example.com/test", dest, 0, 0, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("file should exist: %v", err)
	}
	if len(data) == 0 {
		t.Error("expected non-empty placeholder file")
	}
}

func TestDryDownloader_ExtractTarGz(t *testing.T) {
	dl := NewDryDownloader(nil)
	tmpDir := t.TempDir()
	destDir := filepath.Join(tmpDir, "extracted")

	err := dl.ExtractTarGz(context.Background(), "https://example.com/test.tar.gz", destDir, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should create placeholder files
	for _, name := range []string{"fsbl_ddr4.bin", "payload.bin"} {
		path := filepath.Join(destDir, name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected placeholder file %s to exist", name)
		}
	}
}

func TestDryDownloader_FileExists(t *testing.T) {
	dl := NewDryDownloader(nil)

	// File doesn't exist
	if dl.FileExists("/nonexistent/file", 0, 0) {
		t.Error("expected false for non-existent file")
	}

	// Create a file, should return true even if tiny (ignores size in dry-run)
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "exists.bin")
	os.WriteFile(path, []byte("x"), 0o644)

	if !dl.FileExists(path, 1000, 0) {
		t.Error("expected true for existing file in dry-run mode")
	}
}
