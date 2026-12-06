package windows

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

type runnerFunc func(context.Context, string, ...string) ([]byte, error)

func (f runnerFunc) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	return f(ctx, name, args...)
}
func (runnerFunc) Run(context.Context, string, ...string) error    { return nil }
func (runnerFunc) RunProcess(context.Context, execx.Process) error { return nil }

func TestParseWindowsApplicationsDeduplicatesAndKeepsPartialStatus(t *testing.T) {
	input := []byte(`{"records":[{"ID":"store:Editor","Name":"Editor","Publisher":"Vendor"},{"ID":"store:Editor","Name":"Editor","Publisher":"Vendor"}],"partial":true}`)
	records, partial, err := ParseWindowsApplications(input)
	if err != nil || !partial || len(records) != 1 {
		t.Fatalf("records=%+v partial=%t err=%v", records, partial, err)
	}
}

func TestParseWindowsApplicationsRejectsMalformedAndMissingRecords(t *testing.T) {
	for _, input := range [][]byte{[]byte("not-json"), []byte(`{"partial":false}`)} {
		if _, _, err := ParseWindowsApplications(input); err == nil {
			t.Errorf("ParseWindowsApplications(%q) unexpectedly succeeded", input)
		}
	}
}

func TestWindowsTextDecodesUTF16LE(t *testing.T) {
	text := "Debian\r\nUbuntu\r\n"
	units := append([]uint16{0xfeff}, utf16.Encode([]rune(text))...)
	data := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(data[i*2:], unit)
	}
	if got := windowsText(data); got != text {
		t.Fatalf("decoded text = %q, want %q", got, text)
	}
}

func TestSafeWSLHomeRejectsUnsafeNamesAndPaths(t *testing.T) {
	if got := safeWSLHome("Debian", "/home/alice"); !strings.HasPrefix(got, `\\wsl.localhost\Debian\home\alice`) {
		t.Fatalf("safe WSL home = %q", got)
	}
	for _, test := range []struct{ distro, home string }{{"../Debian", "/home/alice"}, {"Debian", "/root"}, {"Debian", "/home/../etc"}} {
		if got := safeWSLHome(test.distro, test.home); got != "" {
			t.Errorf("safeWSLHome(%q,%q) = %q", test.distro, test.home, got)
		}
	}
}

func TestCollectWSLReportsUnavailableDistroAndKeepsScope(t *testing.T) {
	runner := runnerFunc(func(_ context.Context, name string, args ...string) ([]byte, error) {
		joined := strings.Join(append([]string{name}, args...), " ")
		switch {
		case strings.Contains(joined, "--list --quiet"):
			return []byte("Debian\n"), nil
		case strings.Contains(joined, "WSL_DISTRO_NAME"):
			return []byte("Debian"), nil
		case strings.Contains(joined, "printenv HOME"):
			return []byte("/root"), nil
		default:
			return nil, errors.New("unexpected command")
		}
	})
	result := engine.Inventory{Homes: []string{`C:\Users\alice`}}
	collectWSLWithStat(context.Background(), runner, &result, func(string) error { return errors.New("locked") })
	if len(result.Homes) != 1 {
		t.Fatalf("homes = %v", result.Homes)
	}
	found := false
	for _, coverage := range result.Coverage {
		if coverage.Source == "wsl:Debian" && coverage.Status == "unavailable" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing per-distribution coverage: %+v", result.Coverage)
	}
}

func TestCollectWSLAddsReachableHomesAndMovesDefaultFirst(t *testing.T) {
	runner := runnerFunc(func(_ context.Context, name string, args ...string) ([]byte, error) {
		joined := strings.Join(append([]string{name}, args...), " ")
		switch {
		case strings.Contains(joined, "--list --quiet"):
			return []byte("Debian\nUbuntu\n"), nil
		case strings.Contains(joined, "WSL_DISTRO_NAME"):
			return []byte("Ubuntu"), nil
		case strings.Contains(joined, "-d Debian"):
			return []byte("/root"), nil
		case strings.Contains(joined, "-d Ubuntu"):
			return []byte("/home/alice"), nil
		default:
			return nil, errors.New("unexpected command")
		}
	})
	result := engine.Inventory{Homes: []string{`C:\Users\alice`}}
	collectWSLWithStat(context.Background(), runner, &result, func(string) error { return nil })
	if len(result.Homes) != 2 || !strings.Contains(result.Homes[1], `Ubuntu\home\alice`) {
		t.Fatalf("default distro not first: %v", result.Homes)
	}
	statuses := map[string]string{}
	for _, item := range result.Coverage {
		statuses[item.Source] = item.Status
	}
	if statuses["wsl:Ubuntu"] != "complete" || statuses["wsl:Debian"] != "unavailable" {
		t.Fatalf("per-distro status = %v", statuses)
	}
}

func TestCollectWSLReportsMissingCommand(t *testing.T) {
	runner := runnerFunc(func(context.Context, string, ...string) ([]byte, error) {
		return nil, errors.New("wsl not installed")
	})
	result := engine.Inventory{}
	collectWSL(context.Background(), runner, &result)
	if len(result.Coverage) != 1 || result.Coverage[0].Status != "unavailable" || result.Coverage[0].Category != "wsl" {
		t.Fatalf("coverage = %+v", result.Coverage)
	}
}

func TestStorageModeDistinguishesUnknownFromUnavailable(t *testing.T) {
	unknown := runnerFunc(func(context.Context, string, ...string) ([]byte, error) {
		return []byte("Generic Storage Controller"), nil
	})
	mode, err := storageMode(context.Background(), unknown)
	if err != nil || mode != "unknown" {
		t.Fatalf("mode=%q err=%v", mode, err)
	}
	unavailable := runnerFunc(func(context.Context, string, ...string) ([]byte, error) {
		return nil, errors.New("access denied")
	})
	mode, err = storageMode(context.Background(), unavailable)
	if err == nil || mode != "unknown" {
		t.Fatalf("mode=%q err=%v", mode, err)
	}
}

func TestGPUVendorLeavesUnrecognizedDeviceUnknown(t *testing.T) {
	for input, expected := range map[string]string{"NVIDIA GeForce": "nvidia", "AMD Radeon": "amd", "Intel Arc": "intel", "Virtual Display": "unknown"} {
		if got := gpuVendor(input); got != expected {
			t.Errorf("gpuVendor(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestCatalogMatchesWindowsAppPublisherAndName(t *testing.T) {
	installed := map[string]bool{}
	addCatalogMatches([]apps.Detected{{Name: "Microsoft Visual Studio Code", Publisher: "Microsoft Corporation"}}, installed)
	if !installed["vscode"] {
		t.Fatalf("catalog identity was not added: %v", installed)
	}
}

func TestCollectApplicationsPreservesRegistryAndScoopDetections(t *testing.T) {
	home := t.TempDir()
	scoop := filepath.Join(home, "scoop", "apps", "git")
	if err := os.MkdirAll(scoop, 0700); err != nil {
		t.Fatal(err)
	}
	runner := runnerFunc(func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`{"records":[{"ID":"winget:Git.Git","Name":"Git","Publisher":"The Git Development Community"}],"partial":false}`), nil
	})
	result := engine.Inventory{}
	installed := map[string]bool{}
	collectApplications(context.Background(), runner, &result, home, installed)
	if len(result.DetectedApps) != 2 || !installed["git"] {
		t.Fatalf("apps=%+v installed=%v", result.DetectedApps, installed)
	}
	if len(result.Coverage) != 1 || result.Coverage[0].Category != "applications" || result.Coverage[0].Status != "partial" {
		t.Fatalf("coverage = %+v", result.Coverage)
	}
}

func TestCollectDeveloperToolsReadsVersionManagerDeclarations(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".tool-versions"), []byte("nodejs 20.11.0\npython 3.12.1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runner := runnerFunc(func(context.Context, string, ...string) ([]byte, error) {
		return nil, errors.New("runtime not on PATH")
	})
	result := engine.Inventory{}
	collectDeveloperTools(context.Background(), runner, &result, home)
	if result.Setup.Runtimes["node"] != "20.11.0" || result.Setup.Runtimes["python"] != "3.12.1" {
		t.Fatalf("runtimes = %v", result.Setup.Runtimes)
	}
}
