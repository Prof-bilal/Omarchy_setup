//go:build linux

package omarchy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/linux"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

type bundleFixtureRunner struct{ execx.Runner }

func (bundleFixtureRunner) Run(_ context.Context, name string, args ...string) error {
	if name != "mise" || !slices.Equal(args, []string{"use", "-g", "go@1.25.0"}) {
		return fmt.Errorf("unexpected command %q %q", name, args)
	}
	return nil
}

type snapshotRestoreRunner struct {
	execx.Runner
	installed []string
}

func (r *snapshotRestoreRunner) Run(_ context.Context, name string, args ...string) error {
	if name == "pacman" && slices.Equal(args, []string{"-Q", "--", "git"}) {
		return fmt.Errorf("not installed in fixture")
	}
	if name == "flatpak" && slices.Equal(args, []string{"info", "--user", "app/com.obsproject.Studio//stable"}) {
		return nil
	}
	if name == "mise" && slices.Equal(args, []string{"use", "-g", "go@1.25.0"}) {
		r.installed = append(r.installed, "go@1.25.0")
		return nil
	}
	return fmt.Errorf("unexpected command %q %q", name, args)
}

func (r *snapshotRestoreRunner) RunProcess(_ context.Context, proc execx.Process) error {
	if proc.Name != "sudo" || !slices.Equal(proc.Args, []string{"pacman", "-S", "--needed", "--noconfirm", "--", "git"}) {
		return fmt.Errorf("unexpected package transaction: %q %q", proc.Name, proc.Args)
	}
	r.installed = append(r.installed, "git")
	return nil
}

func TestSingleBootSnapshotExportAndRestore(t *testing.T) {
	ctx := context.Background()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "note.txt"), []byte("fixture note"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := (engine.ExportService{}).ExportUniversal(ctx, engine.UniversalExportRequest{
		OutputDir: t.TempDir(), SourceRoot: src, RelPaths: []string{"note.txt"},
		Inventory: engine.Inventory{
			Setup: profile.Setup{Version: 1, Source: "linux", Hardware: profile.Hardware{GPU: "unknown", Scale: 1},
				Apps: []string{"git"}, Runtimes: map[string]string{"go": "1.24.0"}, Repos: []profile.Repo{}, AI: []profile.AI{}},
			Style: profile.Style{Version: 1, Mode: "dark", Bar: "top"},
		},
		OmarchySnapshot: &linux.OmarchySnapshot{
			OfficialPackages: []string{"git", "git"}, AURPackages: []string{"yay-bin"},
			Flatpaks: []linux.Flatpak{
				{ID: "com.obsproject.Studio", Origin: "flathub"},
				{ID: "org.example.Other", Origin: "different"},
			},
			MiseRuntimes: map[string]string{"go": "1.25.0", "http:fixture": "9.0"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Manifest.Inventory.DeveloperTools {
		if tool.Name == "http:fixture" {
			t.Fatal("custom backend leaked into portable inventory")
		}
	}
	commands := &snapshotRestoreRunner{}
	a := BundleAdapter{Runner: commands, TargetHome: t.TempDir()}
	plan, err := restore.BuildPlan(ctx, res.Directory, a, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Actions) != 4 || len(plan.Unsupported) != 2 ||
		!slices.Contains(plan.Unsupported, "yay-bin: manual installation required for pacman-foreign inventory") {
		t.Fatalf("unexpected single-boot plan: %+v", plan)
	}
	state := filepath.Join(t.TempDir(), "restore-state.json")
	report, err := restore.Execute(ctx, res.Directory, a, plan, state, true, nil)
	if err != nil || report.Completed != 4 || !slices.Equal(commands.installed, []string{"git", "go@1.25.0"}) {
		t.Fatalf("snapshot restore returned %+v, %v, transactions=%v", report, err, commands.installed)
	}
	if data, err := os.ReadFile(filepath.Join(a.TargetHome, "note.txt")); err != nil || string(data) != "fixture note" {
		t.Fatalf("restored note = %q, %v", data, err)
	}
	report, err = restore.Execute(ctx, res.Directory, a, plan, state, true, nil)
	if err != nil || report.Skipped != 4 || len(commands.installed) != 2 {
		t.Fatalf("retry did not preserve completed actions: %+v, %v, transactions=%v", report, err, commands.installed)
	}
	previousID := plan.Preflight.DestinationID
	a.TargetHome = t.TempDir()
	plan, err = restore.BuildPlan(ctx, res.Directory, a, target.UserChoices{})
	if err != nil || plan.Preflight.DestinationID == "" || plan.Preflight.DestinationID == previousID {
		t.Fatalf("a different home did not change target identity: %+v, %v", plan.Preflight, err)
	}
}

func TestBundleAdapterPlanAndRestoreFiles(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	targetHome := t.TempDir()

	if err := os.MkdirAll(filepath.Join(srcDir, "configs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "configs", "starship.toml"), []byte("format = \"$all\""), 0600); err != nil {
		t.Fatal(err)
	}

	m := manifest.Manifest{
		Format:        manifest.Format,
		SchemaVersion: manifest.SchemaVersion,
		Source: manifest.Source{
			OS:             "linux",
			OSVersion:      "Arch",
			ScannerVersion: "test-1.0",
			Scopes:         []string{"local"},
		},
		Inventory: manifest.Inventory{
			Hardware: []manifest.HardwareFact{},
			Applications: []manifest.Application{
				{ID: "app:git", Name: "Git", Source: "local", Confidence: "exact-id"},
				{ID: "app:unknown-tool", Name: "UnknownTool", Source: "local", Confidence: "inferred"},
			},
			DeveloperTools: []manifest.DeveloperTool{
				{ID: "runtime:go", Name: "go", Version: "1.25.0", Source: "local", Confidence: "version-detected"},
			},
			Repositories: []manifest.Repository{},
			Settings:     []manifest.Setting{},
		},
		Coverage: []manifest.Coverage{
			{Category: "hardware", Source: "local", Status: "complete", Reason: "none"},
			{Category: "applications", Source: "local", Status: "complete", Reason: "none"},
			{Category: "developer-tools", Source: "local", Status: "complete", Reason: "none"},
			{Category: "repositories", Source: "local", Status: "complete", Reason: "none"},
			{Category: "files", Source: "local", Status: "complete", Reason: "none"},
			{Category: "settings", Source: "local", Status: "complete", Reason: "none"},
			{Category: "sensitive", Source: "local", Status: "complete", Reason: "none"},
		},
		Selection: manifest.Selection{
			Applications:   []string{"app:git", "app:unknown-tool"},
			DeveloperTools: []string{"runtime:go"},
			Repositories:   []string{},
			Files:          []manifest.File{},
			Settings:       []string{},
		},
		Omissions: []manifest.Omission{},
		Integrity: manifest.Integrity{Algorithm: "sha256"},
	}

	exported, err := bundle.Export(context.Background(), bundle.ExportRequest{
		OutputDir:    outDir,
		SourceRoot:   srcDir,
		RelPaths:     []string{"configs/starship.toml"},
		Policy:       selection.DefaultPolicy(),
		BaseManifest: m,
	})
	if err != nil {
		t.Fatalf("bundle.Export failed: %v", err)
	}

	adapter := BundleAdapter{TargetHome: targetHome, Runner: bundleFixtureRunner{}}
	plan, err := restore.BuildPlan(context.Background(), exported.Directory, adapter, target.UserChoices{
		SkipPackages: true,
	})
	if err != nil {
		t.Fatalf("BuildPlan failed: %v", err)
	}
	fullPlan, err := restore.BuildPlan(context.Background(), exported.Directory, adapter, target.UserChoices{})
	if err != nil {
		t.Fatalf("full BuildPlan failed: %v", err)
	}
	if len(fullPlan.Unsupported) != 1 {
		t.Fatalf("expected 1 unsupported app, got %+v", fullPlan.Unsupported)
	}
	if len(fullPlan.Actions) != 3 {
		t.Fatalf("expected 3 actions (pkg + runtime + file), got %d", len(fullPlan.Actions))
	}

	statePath := filepath.Join(t.TempDir(), "restore-state.json")
	rep, err := restore.Execute(context.Background(), exported.Directory, adapter, plan, statePath, true, nil)
	if err != nil {
		t.Fatalf("restore.Execute failed: %v", err)
	}
	if rep.Completed != 2 {
		t.Fatalf("expected completed runtime and file actions, got %+v", rep)
	}
	got, err := os.ReadFile(filepath.Join(targetHome, "configs", "starship.toml"))
	if err != nil || string(got) != "format = \"$all\"" {
		t.Fatalf("restored file mismatch: %q, err=%v", got, err)
	}
}
