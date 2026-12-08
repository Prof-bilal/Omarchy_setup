//go:build linux

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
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

func TestSelectDeveloperItemsHonorsSelectionsAndRejectsStaleIDs(t *testing.T) {
	inventory := engine.Inventory{Setup: profile.Setup{
		Runtimes: map[string]string{"node": "22.1", "go": "1.26"},
		Repos: []profile.Repo{
			{Remote: "https://example.test/a.git", Path: "work/a"},
			{Remote: "https://example.test/b.git", Path: "work/b"},
		},
	}}
	selected, err := selectDeveloperItems(inventory, []string{"node"}, []string{"https://example.test/b.git\x00work/b"})
	if err != nil || len(selected.Setup.Runtimes) != 1 || selected.Setup.Runtimes["node"] != "22.1" || len(selected.Setup.Repos) != 1 || selected.Setup.Repos[0].Path != "work/b" {
		t.Fatalf("developer selections were not applied: %+v, %v", selected.Setup, err)
	}
	if _, err := selectDeveloperItems(inventory, []string{"removed-runtime"}, nil); err == nil {
		t.Fatal("stale runtime selection accepted")
	}
	if _, err := selectDeveloperItems(inventory, nil, []string{"stale-repository"}); err == nil {
		t.Fatal("stale repository selection accepted")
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

func TestDesktopBridgeJSONShapesMatchFrontend(t *testing.T) {
	setup, err := json.Marshal(engine.Inventory{Setup: profile.Setup{
		Runtimes: map[string]string{"node": "22.1"},
		Repos:    []profile.Repo{{Path: "work/project", Remote: "https://example.test/project.git", Branch: "main"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var inventory struct {
		Setup struct {
			Runtimes map[string]string `json:"runtimes"`
			Repos    []profile.Repo    `json:"git_repos"`
		} `json:"Setup"`
	}
	if err := json.Unmarshal(setup, &inventory); err != nil || inventory.Setup.Runtimes["node"] != "22.1" || len(inventory.Setup.Repos) != 1 || inventory.Setup.Repos[0].Path != "work/project" {
		t.Fatalf("inventory JSON no longer matches the frontend contract: %s (%v)", setup, err)
	}

	inspected, err := json.Marshal(bundle.InspectResult{Manifest: manifest.Manifest{
		Selection: manifest.Selection{Sensitive: manifest.SensitivePayload{Included: true}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var bundleDTO struct {
		Manifest struct {
			Selection struct {
				Sensitive manifest.SensitivePayload `json:"sensitive_payload"`
			} `json:"selection"`
		} `json:"Manifest"`
	}
	if err := json.Unmarshal(inspected, &bundleDTO); err != nil || !bundleDTO.Manifest.Selection.Sensitive.Included {
		t.Fatalf("bundle inspection JSON no longer matches the frontend contract: %s (%v)", inspected, err)
	}

	progress, err := json.Marshal(engine.ProgressEvent{Status: "running"})
	if err != nil {
		t.Fatal(err)
	}
	var progressDTO map[string]any
	if err := json.Unmarshal(progress, &progressDTO); err != nil || progressDTO["Status"] != "running" {
		t.Fatalf("progress event JSON no longer matches the frontend contract: %s (%v)", progress, err)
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
	if _, err := app.ExportBundle("home", "out", []string{"file"}, nil, nil, nil, true, ""); err == nil {
		t.Fatal("sensitive export without a passphrase was accepted")
	}
	if _, err := app.ExportBundle("home", "out", []string{"file"}, nil, nil, nil, false, "secret"); err == nil {
		t.Fatal("passphrase without explicit sensitive consent was accepted")
	}
}

func TestRestoreVaultRequiresApprovalAndNeverOverwrites(t *testing.T) {
	output := t.TempDir()
	targetHome := t.TempDir()
	t.Setenv("HOME", targetHome)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(targetHome, ".ssh")); err != nil {
		t.Fatal(err)
	}
	_, err := bundle.Export(context.Background(), bundle.ExportRequest{
		OutputDir: output, BaseManifest: vaultTestManifest(),
		VaultEntries: []vault.Entry{
			{Name: "ssh/id_ed25519", Data: []byte("private key")},
			{Name: "gitconfig", Data: []byte("[user]\nname = \"Test\"\n")},
		},
		VaultPassphrase: "test passphrase",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp()
	app.startup(context.Background())
	dir := filepath.Join(output, bundle.Directory)
	if _, err := app.RestoreVault(dir, "test passphrase", false); err == nil {
		t.Fatal("vault restore without explicit approval succeeded")
	}
	if _, err := app.RestoreVault(dir, "wrong passphrase", true); err == nil {
		t.Fatal("vault restore accepted a wrong passphrase")
	}
	report, err := app.RestoreVault(dir, "test passphrase", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Results) != 2 || report.Results[0].Status != "failed" || report.Results[1].Status != "completed" {
		t.Fatalf("unexpected safe restore results: %+v", report.Results)
	}
	if _, err := os.Stat(filepath.Join(outside, "id_ed25519")); !os.IsNotExist(err) {
		t.Fatalf("vault write escaped through target symlink: %v", err)
	}
	if err := os.Remove(filepath.Join(targetHome, ".ssh")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(targetHome, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetHome, ".ssh", "id_ed25519"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	report, err = app.RestoreVault(dir, "test passphrase", true)
	if err != nil || report.Results[0].Status != "skipped" || report.Results[1].Status != "skipped" {
		t.Fatalf("existing target files were not preserved: %+v, %v", report, err)
	}
	data, err := os.ReadFile(filepath.Join(targetHome, ".ssh", "id_ed25519"))
	if err != nil || string(data) != "existing" {
		t.Fatalf("existing secret was overwritten: %q, %v", data, err)
	}
}

func vaultTestManifest() manifest.Manifest {
	coverage := []manifest.Coverage{}
	for _, category := range []string{"hardware", "applications", "developer-tools", "repositories", "files", "settings", "sensitive"} {
		coverage = append(coverage, manifest.Coverage{Category: category, Source: "test", Status: "complete", Reason: "none"})
	}
	return manifest.Manifest{
		Format: manifest.Format, SchemaVersion: manifest.SchemaVersion,
		Source:    manifest.Source{OS: "linux", ScannerVersion: "test", Scopes: []string{"local"}},
		Inventory: manifest.Inventory{Hardware: []manifest.HardwareFact{}, Applications: []manifest.Application{}, DeveloperTools: []manifest.DeveloperTool{}, Repositories: []manifest.Repository{}, Settings: []manifest.Setting{}},
		Coverage:  coverage,
		Selection: manifest.Selection{Applications: []string{}, DeveloperTools: []string{}, Repositories: []string{}, Files: []manifest.File{}, Settings: []string{}},
		Omissions: []manifest.Omission{}, Integrity: manifest.Integrity{Algorithm: "sha256"},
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
