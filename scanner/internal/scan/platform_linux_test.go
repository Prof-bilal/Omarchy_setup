//go:build linux

package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

type inventoryRunner map[string]string

func (r inventoryRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	return []byte(r[name+" "+strings.Join(args, " ")]), nil
}
func (inventoryRunner) Run(context.Context, string, ...string) error    { return nil }
func (inventoryRunner) RunProcess(context.Context, execx.Process) error { return nil }

func TestStorageModeUsesStorageControllerLines(t *testing.T) {
	if got := storageMode("01:00.0 VGA compatible controller: NVIDIA Corporation RAID"); got != "unknown" {
		t.Fatalf("GPU line reported as storage: %q", got)
	}
	if got := storageMode("00:17.0 SATA controller: Intel Corporation AHCI Controller"); got != "AHCI controller detected" {
		t.Fatalf("SATA line result = %q", got)
	}
	if got := storageMode("00:17.0 SATA controller: Intel Corporation Controller"); got != "unknown" {
		t.Fatalf("generic SATA line inferred AHCI mode: %q", got)
	}
	if got := storageMode("00:0e.0 RAID bus controller: Intel Corporation Volume Management Device"); got != "RAID controller detected" {
		t.Fatalf("RAID line result = %q", got)
	}
}

func TestLinuxScanExposesInstalledPackagesAndOmarchyTheme(t *testing.T) {
	home := t.TempDir()
	themePath := filepath.Join(home, ".local/state/omarchy/current/theme.name")
	if err := os.MkdirAll(filepath.Dir(themePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(themePath, []byte("tokyo-night\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runner := inventoryRunner{
		"pacman -Qqe":         "git\nneovim\nmy-editor\n",
		"apt-mark showmanual": "git\n",
		"flatpak list --app --columns=application": "org.example.Reader\n",
	}
	result := Result{}
	installed := platform(context.Background(), runner, &result, home)
	if result.ThemeName != "tokyo-night" {
		t.Fatalf("theme = %q", result.ThemeName)
	}
	if !installed["git"] || !installed["my-editor"] {
		t.Fatalf("installed package inventory = %v", installed)
	}
	got := map[string]bool{}
	for _, app := range result.DetectedApps {
		got[app.ID] = true
	}
	for _, id := range []string{"pacman:git", "pacman:neovim", "pacman:my-editor", "apt:git", "flatpak:org.example.Reader"} {
		if !got[id] {
			t.Errorf("missing detected app %q in %+v", id, result.DetectedApps)
		}
	}
}
