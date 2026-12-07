package payload

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteVerifyAndRestoreBlob(t *testing.T) {
	srcDir := t.TempDir()
	bundleDir := t.TempDir()
	targetDir := t.TempDir()

	content := []byte("portable-omarchy-payload-content")
	srcFile := filepath.Join(srcDir, "config.toml")
	if err := os.WriteFile(srcFile, content, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(srcFile)
	if err != nil {
		t.Fatal(err)
	}

	srcRoot, err := os.OpenRoot(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	defer srcRoot.Close()

	blob, err := WriteFromRoot(context.Background(), srcRoot, "config.toml", info.Size(), info.ModTime(), bundleDir)
	if err != nil {
		t.Fatalf("WriteFromRoot failed: %v", err)
	}

	bundleRoot, err := os.OpenRoot(bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	defer bundleRoot.Close()

	if err := VerifyBlob(context.Background(), bundleRoot, blob.SHA256, blob.Size); err != nil {
		t.Fatalf("VerifyBlob failed: %v", err)
	}

	if err := RestoreFile(context.Background(), bundleRoot, blob.SHA256, blob.Size, targetDir, "nested/config.toml", false); err != nil {
		t.Fatalf("RestoreFile failed: %v", err)
	}
	if err := RestoreFile(context.Background(), bundleRoot, blob.SHA256, blob.Size, targetDir, "nested/config.toml", false); err != nil {
		t.Fatalf("retry after a successful unrecorded restore: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(targetDir, "nested/config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("restored content mismatch: %q", got)
	}
	existingPath := filepath.Join(targetDir, "nested/config.toml")
	replacement := make([]byte, len(content))
	if err := os.WriteFile(existingPath, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if err := RestoreFile(context.Background(), bundleRoot, blob.SHA256, blob.Size, targetDir, "nested/config.toml", false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("changed destination must produce a conflict: %v", err)
	}
	if got, err := os.ReadFile(existingPath); err != nil || string(got) != string(replacement) {
		t.Fatalf("conflicted destination was modified: %q, %v", got, err)
	}
	outside := t.TempDir()
	for _, rel := range []string{"../escape.txt", "/escape.txt", "nested/../escape.txt"} {
		if err := RestoreFile(context.Background(), bundleRoot, blob.SHA256, blob.Size, targetDir, rel, true); err == nil {
			t.Fatalf("accepted unsafe path %q", rel)
		}
	}
	if err := os.Symlink(outside, filepath.Join(targetDir, "outside")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if err := RestoreFile(context.Background(), bundleRoot, blob.SHA256, blob.Size, targetDir, "outside/escape.txt", true); err == nil {
		t.Fatal("followed destination parent outside target directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "escape.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside file check: %v", err)
	}
}

func TestVerifyBlobDetectsCorruption(t *testing.T) {
	srcDir := t.TempDir()
	bundleDir := t.TempDir()
	srcFile := filepath.Join(srcDir, "data.txt")
	if err := os.WriteFile(srcFile, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(srcFile)
	srcRoot, _ := os.OpenRoot(srcDir)
	defer srcRoot.Close()

	blob, err := WriteFromRoot(context.Background(), srcRoot, "data.txt", info.Size(), info.ModTime(), bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	relBlob, _ := RelBlobPath(blob.SHA256)
	if err := os.WriteFile(filepath.Join(bundleDir, filepath.FromSlash(relBlob)), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}

	bundleRoot, _ := os.OpenRoot(bundleDir)
	defer bundleRoot.Close()
	if err := VerifyBlob(context.Background(), bundleRoot, blob.SHA256, blob.Size); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch, got %v", err)
	}
}
