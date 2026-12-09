package scanreport

import (
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

func fixture() engine.Inventory {
	return engine.Inventory{
		Setup: profile.Setup{Version: 1, Source: "linux", Hardware: profile.Hardware{GPU: "unknown", Scale: 1}, Apps: []string{}, Runtimes: map[string]string{}, Repos: []profile.Repo{}, AI: []profile.AI{}},
		Style: profile.Style{Version: 1, Mode: "dark", Bar: "top"},
		Homes: []string{"/home/private"}, Wallpaper: "/home/private/wallpaper.png", Notes: []string{"private path"},
		DetectedApps: []apps.Detected{{ID: "pkg:git", Name: "Git"}},
	}
}

func TestReportRoundTripRedactsMachinePaths(t *testing.T) {
	inventory := fixture()
	report := New(inventory)
	data, err := report.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "/home/private") {
		t.Fatal("scan report exposed a local home path")
	}
	parsed, err := Parse(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Inventory.Setup.Source != "linux" || parsed.Inventory.DetectedApps[0].Name != "Git" {
		t.Fatalf("report content did not round-trip: %#v", parsed.Inventory)
	}
}

func TestParseRejectsUnsupportedAndTrailingData(t *testing.T) {
	for _, data := range []string{
		`{"format":"wrong","version":1}`,
		`{"format":"org.omarchysetup.scan-report","version":1} {}`,
		strings.Repeat("x", maxBytes+1),
	} {
		if _, err := Parse(strings.NewReader(data)); err == nil {
			t.Fatalf("Parse accepted invalid report data: %.60q", data)
		}
	}
}

func TestMergeKeepsBothInventoriesAndDisambiguatesProjectPaths(t *testing.T) {
	current := fixture()
	current.Setup.Repos = []profile.Repo{{Remote: "https://example.test/linux.git", Path: "Projects/app", Auth: "https"}}
	other := fixture()
	other.Setup.Source = "windows"
	other.Setup.Repos = []profile.Repo{{Remote: "https://example.test/windows.git", Path: "Projects/app", Auth: "https"}}
	other.Setup.Runtimes["node"] = "22.1.0"
	other.DetectedApps = append(other.DetectedApps, apps.Detected{ID: "winget:git", Name: "Git for Windows"})

	merged, err := Merge(current, New(other))
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.DetectedApps) != 2 || len(merged.Setup.Repos) != 2 || merged.Setup.Repos[1].Path != "Projects/app-windows" {
		t.Fatalf("unexpected combined scan: %#v", merged)
	}
	if merged.Setup.Source != "linux" || merged.Setup.Runtimes["node"] != "22.1.0" {
		t.Fatalf("combined scan lost source metadata: %#v", merged.Setup)
	}
}
