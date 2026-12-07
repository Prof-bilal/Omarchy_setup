//go:build linux

package ubuntu

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

func TestUbuntuPlanUsesUbuntuPolicyAndNotArchNames(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "note.txt"), []byte("ubuntu"), 0600); err != nil {
		t.Fatal(err)
	}
	m := manifest.Manifest{
		Format:        manifest.Format,
		SchemaVersion: manifest.SchemaVersion,
		Source:        manifest.Source{OS: "windows", OSVersion: "11", ScannerVersion: "1.0", Scopes: []string{"user"}},
		Inventory: manifest.Inventory{
			Hardware: []manifest.HardwareFact{},
			Applications: []manifest.Application{
				{ID: "app:fd", Name: "fd", Source: "winget", Confidence: "exact-id"},
				{ID: "app:lazygit", Name: "Lazygit", Source: "winget", Confidence: "exact-id"},
			},
			DeveloperTools: []manifest.DeveloperTool{},
			Repositories:   []manifest.Repository{},
			Settings:       []manifest.Setting{},
		},
		Coverage: []manifest.Coverage{
			{Category: "hardware", Source: "user", Status: "complete", Reason: "none"},
			{Category: "applications", Source: "user", Status: "complete", Reason: "none"},
			{Category: "developer-tools", Source: "user", Status: "complete", Reason: "none"},
			{Category: "repositories", Source: "user", Status: "complete", Reason: "none"},
			{Category: "files", Source: "user", Status: "complete", Reason: "none"},
			{Category: "settings", Source: "user", Status: "complete", Reason: "none"},
			{Category: "sensitive", Source: "user", Status: "complete", Reason: "none"},
		},
		Selection: manifest.Selection{
			Applications:   []string{"app:fd", "app:lazygit"},
			DeveloperTools: []string{},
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
		RelPaths:     []string{"note.txt"},
		Policy:       selection.DefaultPolicy(),
		BaseManifest: m,
	})
	if err != nil {
		t.Fatal(err)
	}

	plan, err := restore.BuildPlan(context.Background(), exported.Directory, Adapter{TargetHome: t.TempDir()}, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Actions[0].TargetRef != "apt:fd-find" {
		t.Fatalf("expected Ubuntu-specific apt:fd-find, got %q", plan.Actions[0].TargetRef)
	}
	if len(plan.Unsupported) != 1 {
		t.Fatalf("expected app:lazygit unsupported on Ubuntu policy, got %+v", plan.Unsupported)
	}
}
