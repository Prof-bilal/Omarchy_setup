//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
)

func TestSelectAppsKeepsOnlyChosenCatalogMatches(t *testing.T) {
	inventory := engine.Inventory{
		DetectedApps: []apps.Detected{{ID: "winget:Git.Git", Name: "Git"}, {ID: "custom:tool", Name: "Tool"}},
		Setup:        profile.Setup{Apps: []string{"git", "custom"}},
	}
	got := selectApps(inventory, []string{"winget:Git.Git", "custom:tool"})
	if len(got.DetectedApps) != 2 || len(got.Setup.Apps) != 1 || got.Setup.Apps[0] != "git" {
		t.Fatalf("selected apps were not filtered correctly: %#v", got)
	}
}

func TestTargetAdapterSelection(t *testing.T) {
	for _, id := range []string{"omarchy", "ubuntu", "fedora"} {
		adapter, err := targetAdapter(id)
		if err != nil || adapter.ID() != id {
			t.Fatalf("target %s: %v, %v", id, adapter, err)
		}
	}
	if _, err := targetAdapter("windows"); err == nil {
		t.Fatal("unsupported target accepted")
	}
}

func TestRestoreRequiresApproval(t *testing.T) {
	app := NewApp()
	if _, err := app.Restore("", restore.Plan{}, false); err == nil {
		t.Fatal("unapproved restore accepted")
	}
}

func TestExportRequiresSensitiveConsentAndVaultPassphraseTogether(t *testing.T) {
	app := NewApp()
	if _, err := app.ExportBundle("home", "out", []string{"file"}, nil, true, ""); err == nil {
		t.Fatal("sensitive export without a passphrase was accepted")
	}
	if _, err := app.ExportBundle("home", "out", []string{"file"}, nil, false, "secret"); err == nil {
		t.Fatal("passphrase without explicit sensitive consent was accepted")
	}
}

func TestOperationIsExclusiveAndCancelable(t *testing.T) {
	app := NewApp()
	app.startup(context.Background())
	ctx, done, err := app.beginOperation()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := app.beginOperation(); err == nil {
		t.Fatal("concurrent operation accepted")
	}
	app.CancelOperation()
	if ctx.Err() != context.Canceled {
		t.Fatalf("operation was not canceled: %v", ctx.Err())
	}
	done()
	if _, nextDone, err := app.beginOperation(); err != nil {
		t.Fatal(err)
	} else {
		nextDone()
	}
}

func TestRelativePathsRejectOutsideAndDeduplicate(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(inside), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := relativePaths(root, []string{inside, inside})
	if err != nil || len(got) != 1 || got[0] != filepath.Join("Documents", "note.txt") {
		t.Fatalf("unexpected relative selection %v: %v", got, err)
	}
	if _, err := relativePaths(root, []string{filepath.Dir(root)}); err == nil {
		t.Fatal("outside path accepted")
	}
}

func TestBrowseDirectoryStaysInRootAndHidesSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Documents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "outside-link")); err != nil {
		t.Fatal(err)
	}
	app := NewApp()
	got, err := app.BrowseDirectory(root, ".")
	if err != nil || len(got) != 2 || !got[0].Directory || got[1].Path != "notes.txt" || got[1].Size != 5 {
		t.Fatalf("unexpected safe directory listing: %+v, %v", got, err)
	}
	if _, err := app.BrowseDirectory(root, "../"); err == nil {
		t.Fatal("directory traversal was accepted")
	}
	if _, err := app.BrowseDirectory(root, "outside-link"); err == nil {
		t.Fatal("symlink directory was browsable")
	}
}

func TestEstimateFilesUsesExportSelectionPolicy(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cache", "tmp"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewApp()
	app.startup(context.Background())
	got, err := app.EstimateFiles(root, []string{"notes.txt", ".cache"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Files != 1 || got.Bytes != 5 || len(got.Omissions) != 1 {
		t.Fatalf("estimate did not match export policy: %+v", got)
	}
}

func TestReviewCompatibilityUsesCatalogAndPreservesUnknowns(t *testing.T) {
	app := NewApp()
	got := app.ReviewCompatibility([]apps.Detected{
		{ID: "winget:Git.Git", Name: "Git"},
		{ID: "custom:private", Name: "Private Tool"},
	})
	if len(got) != 2 || !got[0].Known || len(got[0].Routes) == 0 || got[0].VerifiedOn == "" {
		t.Fatalf("known application route missing: %+v", got)
	}
	if got[1].Known || len(got[1].Routes) != 0 || got[1].Name != "Private Tool" {
		t.Fatalf("unknown app was misclassified or hidden: %+v", got[1])
	}
}
