package macos

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

type mockMacRunner struct {
	outputs map[string]string
}

func (m mockMacRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	for k, v := range m.outputs {
		if strings.Contains(key, k) {
			return []byte(v), nil
		}
	}
	return nil, errors.New("not mocked")
}

func (m mockMacRunner) Run(ctx context.Context, name string, args ...string) error { return nil }
func (m mockMacRunner) RunProcess(ctx context.Context, p execx.Process) error {
	if p.Name != "plutil" || !slices.Equal(p.Args, []string{"-convert", "json", "-o", "-", "-"}) || p.Timeout <= 0 {
		return errors.New("unexpected plist conversion")
	}
	_, err := io.Copy(p.Stdout, p.Stdin)
	return err
}

func TestCollectMacOSAppleSiliconAndT2Diagnostics(t *testing.T) {
	runner := mockMacRunner{
		outputs: map[string]string{
			"sw_vers":             "15.3.1",
			"hw.optional.arm64":   "1",
			"SPDisplaysDataType":  `{"SPDisplaysDataType":[{"sppci_model":"Apple M3 Max","spdisplays_ndrvs":[{"spdisplays_retina":"spdisplays_yes"}]}]}`,
			"SPiBridgeDataType":   `{"SPiBridgeDataType":[{"ibridge_model_name":"Apple T2 Security Chip"}]}`,
			"SPAirPortDataType":   `{"SPAirPortDataType":[{"spairport_airport_interfaces":[{"spairport_wireless_card_type":"Broadcom"}]}]}`,
			"fdesetup status":     "FileVault is On.",
			"brew info":           `{"formulae":[{"name":"git"},{"name":"neovim"}],"casks":[{"token":"visual-studio-code","name":["Visual Studio Code"]}]}`,
			"AppleInterfaceStyle": "Dark",
			"com.apple.dock":      "bottom",
			"mas list":            "497799835 Xcode (26.1)\n",
		},
	}

	snap := Collect(context.Background(), runner, t.TempDir())
	if snap.OSVersion != "15.3.1" || snap.Arch != "arm64" || snap.GPU != "apple" || snap.Scale != 2 {
		t.Fatalf("unexpected hardware snapshot: %+v", snap)
	}
	if snap.ThemeMode != "dark" || snap.BarPosition != "bottom" {
		t.Fatalf("unexpected appearance: mode=%s bar=%s", snap.ThemeMode, snap.BarPosition)
	}
	if snap.IsAppleT2 || !snap.FileVaultOn {
		t.Fatalf("Apple Silicon should not have Intel T2 state: %+v", snap)
	}
	if len(snap.Apps) != 4 || snap.Apps[3].ID != "mas:497799835" || snap.Apps[3].Name != "Xcode" {
		t.Fatalf("expected brew and Mac App Store inventory: %+v", snap.Apps)
	}
	if len(snap.Notes) < 3 {
		t.Fatalf("expected advisory notes for arm64/Broadcom/FileVault, got %+v", snap.Notes)
	}
	runner.outputs["hw.optional.arm64"] = "0"
	runner.outputs["diskutil info -plist /"] = `{"FilesystemType":"apfs"}`
	intel := Collect(context.Background(), runner, t.TempDir())
	if intel.Arch != "amd64" || !intel.IsAppleT2 || !slices.ContainsFunc(intel.Notes, func(s string) bool {
		return strings.Contains(s, "boots from APFS")
	}) {
		t.Fatalf("missing Intel T2 or APFS evidence: %+v", intel)
	}
}

func TestCIDATAVolumesConfirmsLabelAndMount(t *testing.T) {
	runner := mockMacRunner{outputs: map[string]string{
		"diskutil list -plist":         `{"AllDisksAndPartitions":[{"Partitions":[{"DeviceIdentifier":"disk3s1","VolumeName":"CIDATA"},{"DeviceIdentifier":"disk4s1","VolumeName":"cidata"},{"DeviceIdentifier":"disk5s1","VolumeName":"CIDATA"},{"DeviceIdentifier":"disk6s1","VolumeName":"CIDATA"}]}]}`,
		"diskutil info -plist disk3s1": `{"VolumeName":"CIDATA","MountPoint":"/Volumes/CIDATA"}`,
		"diskutil info -plist disk4s1": `{"VolumeName":"cidata","MountPoint":"/Volumes/cidata 1"}`,
		"diskutil info -plist disk5s1": `{"VolumeName":"CIDATA","MountPoint":"/Volumes/CIDATA 2","ReadOnlyVolume":true}`,
		"diskutil info -plist disk6s1": `{"VolumeName":"Other","MountPoint":"/Volumes/CIDATA 3"}`,
	}}
	if got := CIDATAVolumes(context.Background(), runner); !slices.Equal(got, []string{"/Volumes/CIDATA", "/Volumes/cidata 1"}) {
		t.Fatalf("unexpected CIDATA volumes: %q", got)
	}
	delete(runner.outputs, "diskutil list -plist")
	runner.outputs["diskutil info -plist /Volumes/CIDATA"] = runner.outputs["diskutil info -plist disk3s1"]
	if got := CIDATAVolumes(context.Background(), runner); !slices.Equal(got, []string{"/Volumes/CIDATA"}) {
		t.Fatalf("unexpected CIDATA fallback: %q", got)
	}
}

func TestWallpaperAndTerminalProbes(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Applications", "Fixture.app"), 0700); err != nil {
		t.Fatal(err)
	}
	support := filepath.Join(home, "Library", "Application Support")
	index := filepath.Join(support, "com.apple.wallpaper", "Store", "Index.plist")
	db := filepath.Join(support, "Dock", "desktoppicture.db")
	for _, path := range []string{index, db} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	runner := mockMacRunner{outputs: map[string]string{
		"Fixture.app/Contents/Info.plist": `{"CFBundleIdentifier":"example.Fixture","CFBundleDisplayName":"Fixture"}`,
		"Choices.0.Files.0.relative":      "file:///Pictures/A%20B.png",
		"sqlite3 -readonly":               "/Pictures/legacy.jpg",
		"Default Window Settings":         "Basic",
		"Default Bookmark Guid":           "fixture-guid",
		"New Bookmarks.0.Guid":            "fixture-guid",
		"New Bookmarks.0.Normal Font":     "Menlo-Regular 14",
	}}
	snap := Collect(context.Background(), runner, home)
	if snap.Wallpaper != "/Pictures/A B.png" || snap.Font != "Menlo-Regular" || snap.FontSize != 14 ||
		!slices.Contains(snap.Notes, "Terminal.app default profile: Basic") ||
		!slices.ContainsFunc(snap.Apps, func(app apps.Detected) bool { return app.ID == "bundle:example.Fixture" && app.Name == "Fixture" }) {
		t.Fatalf("unexpected terminal or wallpaper metadata: %+v", snap)
	}
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	if snap := Collect(context.Background(), runner, home); snap.Wallpaper != "/Pictures/legacy.jpg" {
		t.Fatalf("legacy wallpaper path = %q", snap.Wallpaper)
	}
}
