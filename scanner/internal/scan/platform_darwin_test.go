package scan

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
)

type darwinFixtureRunner struct{ emptyRunner }

func (darwinFixtureRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	switch name {
	case "brew":
		return []byte(`{"formulae":[{"name":"ripgrep"}],"casks":[]}`), nil
	case "sysctl":
		return []byte("1"), nil
	case "sw_vers":
		return []byte("15.3.1"), nil
	case "defaults":
		if slices.Contains(args, "AppleInterfaceStyle") {
			return []byte("Dark"), nil
		}
	}
	return nil, nil
}

func TestDarwinCollectorConnectsPlatformInventory(t *testing.T) {
	home := t.TempDir()
	ghostty := filepath.Join(home, "Library", "Application Support", "com.mitchellh.ghostty")
	if err := os.MkdirAll(ghostty, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ghostty, "config.ghostty"), []byte("font-family = Menlo\nfont-size = 14\n"), 0600); err != nil {
		t.Fatal(err)
	}
	inventory, err := (Collector{Commands: darwinFixtureRunner{}}).Scan(context.Background(), engine.ScanRequest{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if err := inventory.Setup.Validate(); err != nil {
		t.Fatal(err)
	}
	if inventory.Setup.Source != "darwin" || inventory.Setup.Hardware.GPU != "apple" ||
		inventory.Style.Mode != "dark" || inventory.SourceVersion != "15.3.1" ||
		inventory.Style.Font != "Menlo" || inventory.Style.FontSize != 14 || !slices.Contains(inventory.Setup.Apps, "ripgrep") {
		t.Fatalf("macOS probe results not in scan output: %+v", inventory)
	}
}
