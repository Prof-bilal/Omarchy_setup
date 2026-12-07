package selection

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestBuildSelectionFiltersSymlinksExcludedAndTooLarge(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".cache"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".cache", "tmp.bin"), []byte("cached"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "big.bin"), []byte("0123456789abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "notes.txt"), filepath.Join(dir, "link.txt")); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		t.Logf("Windows symlink unavailable; link path will test inaccessible-file handling: %v", err)
	}

	policy := DefaultPolicy()
	policy.MaxFileBytes = 8

	res, err := Build(context.Background(), dir, []string{
		"notes.txt",
		".cache/tmp.bin",
		"big.bin",
		"link.txt",
		"../escape.txt",
		"missing.txt",
		"NOTES.txt",
	}, policy)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].RelPath != "notes.txt" {
		t.Fatalf("unexpected candidates: %+v", res.Candidates)
	}
	if len(res.Omissions) != 6 {
		t.Fatalf("expected 6 omissions, got %d: %+v", len(res.Omissions), res.Omissions)
	}
}

func TestBuildOmissionsDoNotExposeVaultPaths(t *testing.T) {
	dir := t.TempDir()
	paths := []string{".ssh/private", ".gitconfig", ".claude/settings.json"}
	for _, rel := range paths {
		name := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("sensitive fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Build(context.Background(), dir, paths, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 0 || len(res.Omissions) != len(paths) {
		t.Fatalf("unexpected selection: %+v", res)
	}
	for _, o := range res.Omissions {
		if o.ItemID != "" || o.Reason != "excluded-by-policy" {
			t.Fatalf("unexpected omission: %+v", o)
		}
	}
}

func TestBuildRecursesVisibleHomeAndExplicitSettings(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{
		"Documents/second.txt", "Documents/first.txt", "Documents/.env", "Documents/.git/config",
		".config/omarchy/settings.toml", ".config/unselected.conf", ".ssh/private",
	} {
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{".", ".config/omarchy", "Documents/first.txt"}
	res, err := Build(context.Background(), dir, args, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, candidate := range res.Candidates {
		paths = append(paths, candidate.RelPath)
	}
	want := []string{"Documents/first.txt", "Documents/second.txt", ".config/omarchy/settings.toml"}
	if !slices.Equal(paths, want) || res.Incomplete || len(res.Omissions) != 4 {
		t.Fatalf("unexpected directory selection: %+v", res)
	}
	policy := DefaultPolicy()
	policy.MaxFiles = 1
	res, err = Build(context.Background(), dir, args, policy)
	if err != nil || !res.Incomplete || len(res.Candidates) != 1 {
		t.Fatalf("file limit must mark the selection incomplete: %+v, %v", res, err)
	}
}
