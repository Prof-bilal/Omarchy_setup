//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/gunner"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/fedora"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/ubuntu"
)

type installTopologyFixture struct {
	execx.Runner
	parent string
}

func (f installTopologyFixture) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	switch {
	case name == "findmnt":
		return []byte("/dev/sdb1\n"), nil
	case name == "lsblk" && args[0] == "-dnrpo":
		return []byte("/dev/sda disk\n"), nil
	case name == "lsblk" && args[0] == "-snrpo":
		return []byte("/dev/sdb1 part\n" + f.parent), nil
	}
	return nil, errors.New("unexpected topology probe")
}

func TestParseRequestPreservesSupportedOperations(t *testing.T) {
	req, err := parseRequest([]string{"retry"})
	if err != nil || req.TargetID != "omarchy" || req.Operation != engine.TargetRetry {
		t.Fatalf("request=%+v err=%v", req, err)
	}
	req, err = parseRequest([]string{"stage", "source", "destination"})
	if err != nil || req.Operation != engine.TargetStage || req.Source != "source" || req.Destination != "destination" {
		t.Fatalf("request=%+v err=%v", req, err)
	}
	if _, err := parseRequest([]string{"unknown"}); err == nil {
		t.Fatal("unknown operation accepted")
	}
}

func exportRestoreFixture(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "note.txt"), []byte("portable fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := (engine.ExportService{}).ExportUniversal(context.Background(), engine.UniversalExportRequest{
		OutputDir: t.TempDir(), SourceRoot: src, RelPaths: []string{"note.txt"},
		Inventory: engine.Inventory{
			Setup: profile.Setup{Version: 1, Source: "linux", Hardware: profile.Hardware{GPU: "unknown", Scale: 1},
				Apps: []string{"fd"}, Runtimes: map[string]string{}, Repos: []profile.Repo{}, AI: []profile.AI{}},
			Style: profile.Style{Version: 1, Mode: "dark", Bar: "top"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res.Directory
}

func TestRestoreBundleCLIOnUbuntuAndFedora(t *testing.T) {
	ctx := context.Background()
	bundleDir := exportRestoreFixture(t)
	res, err := (engine.ExportService{}).InspectBundle(ctx, bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	cidata := filepath.Dir(bundleDir)
	config := filepath.Join(cidata, gunner.ConfigFile)
	for _, digest := range []string{res.Manifest.Integrity.ManifestDigest, "wrong-digest"} {
		data, err := json.Marshal(map[string]any{
			"omarchy_install": map[string]string{"migration_manifest_digest": digest},
			"disk_config": map[string]any{"device_modifications": []map[string]any{
				{"device": "/dev/disk/by-id/fixture", "wipe": true},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(config, data, 0600); err != nil {
			t.Fatal(err)
		}
		err = verifyInstallBundle(ctx, installTopologyFixture{parent: "/dev/sdb disk\n"}, cidata)
		if (err == nil) != (digest == res.Manifest.Integrity.ManifestDigest) {
			t.Fatalf("verify-install-bundle with %q returned %v", digest, err)
		}
		if digest == res.Manifest.Integrity.ManifestDigest {
			for _, tc := range []struct {
				parents string
				want    error
			}{
				{"/dev/sda disk\n", gunner.ErrStagingSameDisk},
				{"", gunner.ErrStagingUnknown},
				{"/dev/sdb disk\n/dev/sdc disk\n", gunner.ErrStagingUnknown},
			} {
				if err := verifyInstallBundle(ctx, installTopologyFixture{parent: tc.parents}, cidata); !errors.Is(err, tc.want) {
					t.Fatalf("verify-install-bundle with parents %q returned %v, want %v", tc.parents, err, tc.want)
				}
			}
		}
	}
	for id, release := range map[string]string{"ubuntu": ubuntu.SupportedRelease, "fedora": fedora.SupportedRelease} {
		t.Run(id, func(t *testing.T) {
			home := t.TempDir()
			note := filepath.Join(home, "note.txt")
			flags := []string{"restore-bundle", "--target", id, "--target-home", home}
			if err := run(ctx, append(append([]string{}, flags...), "--dry-run", bundleDir)); err != nil {
				t.Fatal(err)
			}
			if err := run(ctx, append(append([]string{}, flags...), bundleDir)); !errors.Is(err, restore.ErrApprovalRequired) {
				t.Fatalf("unapproved restore returned %v", err)
			}
			if _, err := os.Stat(note); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("dry-run or unapproved run wrote a file: %v", err)
			}
			args := append(flags, "--skip-packages", "--yes", bundleDir)
			err := run(ctx, args)
			if target.CheckLinuxRelease(nil, id, release) != nil {
				if err == nil || !strings.Contains(err.Error(), "target requires "+id) {
					t.Fatalf("unsupported target returned %v", err)
				}
				if _, err := os.Stat(note); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("blocked restore wrote a file: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(note); err != nil || string(data) != "portable fixture" {
				t.Fatalf("restored note = %q, %v", data, err)
			}
			if err := run(ctx, args); err != nil {
				t.Fatalf("retry: %v", err)
			}
		})
	}
}

// This opt-in test changes the guest's package database. Run it in a disposable VM.
func TestNativePackageRestore(t *testing.T) {
	distro := os.Getenv("OMARCHY_NATIVE_RESTORE_TEST")
	if distro == "" {
		t.Skip("disposable VM package test is opt-in")
	}
	if os.Geteuid() != 0 {
		t.Fatal("native package test requires guest root")
	}
	var release string
	var query []string
	switch distro {
	case "ubuntu":
		release = ubuntu.SupportedRelease
		query = []string{"dpkg-query", "-W", "-f=${db:Status-Status}", "fd-find"}
	case "fedora":
		release = fedora.SupportedRelease
		query = []string{"rpm", "-q", "--", "fd-find"}
	default:
		t.Fatal("unexpected guest distro")
	}
	if err := target.CheckLinuxRelease(nil, distro, release); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	installed := func() bool {
		out, err := exec.CommandContext(ctx, query[0], query[1:]...).Output()
		return err == nil && (distro == "fedora" || string(out) == "installed")
	}
	if installed() {
		t.Fatal("native package test requires a guest without fd-find")
	}
	bundleDir := exportRestoreFixture(t)
	home := t.TempDir()
	note := filepath.Join(home, "note.txt")
	flags := []string{"restore-bundle", "--target", distro, "--target-home", home}
	if err := run(ctx, append(append([]string{}, flags...), "--dry-run", bundleDir)); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, append(append([]string{}, flags...), bundleDir)); !errors.Is(err, restore.ErrApprovalRequired) || installed() {
		t.Fatalf("dry run or unapproved restore changed guest packages: %v", err)
	}
	if err := os.WriteFile(note, []byte("keep this file"), 0600); err != nil {
		t.Fatal(err)
	}
	args := append(flags, "--yes", bundleDir)
	if err := run(ctx, args); !errors.Is(err, os.ErrExist) || !installed() {
		t.Fatalf("expected an installed package and preserved file conflict: %v", err)
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != "keep this file" {
		t.Fatalf("conflicting file changed: %q, %v", data, err)
	}
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, args); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != "portable fixture" {
		t.Fatalf("file restore after conflict returned %q, %v", data, err)
	}
	if err := run(ctx, args); err != nil {
		t.Fatalf("completed restore could not be retried: %v", err)
	}
	if marker := os.Getenv("OMARCHY_NATIVE_RESTORE_RESULT"); marker != "" {
		if err := os.WriteFile(marker, []byte("passed\n"), 0600); err != nil {
			t.Fatalf("write native restore test marker: %v", err)
		}
	}
}

func TestNativeWindowsSourceBundle(t *testing.T) {
	distro := os.Getenv("OMARCHY_NATIVE_RESTORE_TEST")
	bundleDir := os.Getenv("OMARCHY_WINDOWS_SOURCE_BUNDLE")
	if distro == "" || bundleDir == "" {
		t.Skip("Windows-source restore test is opt-in inside the disposable target VM")
	}
	if os.Geteuid() != 0 {
		t.Fatal("native Windows-source restore test requires guest root")
	}
	if distro != "ubuntu" && distro != "fedora" {
		t.Fatalf("unexpected target distro %q", distro)
	}
	inspected, err := bundle.Inspect(context.Background(), bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	if inspected.Manifest.Source.OS != "windows" || len(inspected.Manifest.Selection.Files) != 1 {
		t.Fatalf("unexpected imported source bundle: OS=%q files=%d", inspected.Manifest.Source.OS, len(inspected.Manifest.Selection.Files))
	}
	const relativePath = ".omarchy-cross-platform-proof"
	if inspected.Manifest.Selection.Files[0].DisplayPath != relativePath {
		t.Fatalf("source bundle contains %q, want %q", inspected.Manifest.Selection.Files[0].DisplayPath, relativePath)
	}
	// This test proves portable file restore; runtime installation is covered by its own VM test.
	inspected.Manifest.Inventory.DeveloperTools = []manifest.DeveloperTool{}
	inspected.Manifest.Selection.DeveloperTools = []string{}
	if err := manifest.Seal(&inspected.Manifest); err != nil {
		t.Fatal(err)
	}
	manifestData, err := json.Marshal(inspected.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "manifest.json"), manifestData, 0600); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(bundleDir, bundle.JournalFile)
	journalData, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	var journal bundle.Journal
	if err := json.Unmarshal(journalData, &journal); err != nil {
		t.Fatal(err)
	}
	journal.ManifestDigest = inspected.Manifest.Integrity.ManifestDigest
	if err := bundle.WriteJournal(bundleDir, journal); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	targetPath := filepath.Join(home, filepath.FromSlash(relativePath))
	if err := os.WriteFile(targetPath, []byte("preserve existing target data"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"restore-bundle", "--target", distro, "--target-home", home, "--skip-packages", "--yes", bundleDir}
	if err := run(context.Background(), args); !errors.Is(err, os.ErrExist) {
		t.Fatalf("restore should preserve an existing target file, got %v", err)
	}
	data, err := os.ReadFile(targetPath)
	if err != nil || string(data) != "preserve existing target data" {
		t.Fatalf("existing target file changed: %q, %v", data, err)
	}
	if err := os.Remove(targetPath); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), args); err != nil {
		t.Fatalf("restore Windows-produced bundle: %v", err)
	}
	data, err = os.ReadFile(targetPath)
	if err != nil || string(data) != "windows source fixture\n" {
		t.Fatalf("restored Windows file = %q, %v", data, err)
	}
	if err := run(context.Background(), args); err != nil {
		t.Fatalf("idempotent retry of Windows-produced bundle: %v", err)
	}
	if marker := os.Getenv("OMARCHY_WINDOWS_SOURCE_RESULT"); marker != "" {
		if err := os.WriteFile(marker, []byte("passed\n"), 0600); err != nil {
			t.Fatalf("write Windows-source restore marker: %v", err)
		}
	}
}
