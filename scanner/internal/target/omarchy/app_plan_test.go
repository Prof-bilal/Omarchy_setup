//go:build linux

package omarchy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

const verifiedConfig = `[remote "omarchy-setup-flathub-verified"]
url=https://dl.flathub.org/repo/
gpg-verify=true
xa.subset=verified
`

func TestInvalidPlanDoesNotPreventLegacyStaging(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	put(t, filepath.Join(source, "style_profile.json"), `{"schema_version":1,"mode":"dark","bar_position":"top"}`)
	put(t, filepath.Join(source, apps.PlanFile), `{"schema_version":1,"choices":[{"app":"photoshop","decision":"install","route":"gimp","command":"sudo arbitrary"}]}`)
	dest := filepath.Join(dir, "staged")
	if err := Stage(source, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, apps.PlanFile)); !os.IsNotExist(err) {
		t.Fatal("invalid app plan staged")
	}
	if _, err := os.Stat(filepath.Join(dest, "style_profile.json")); err != nil {
		t.Fatal(err)
	}
}

func TestVerifiedRemoteAndFlatpakRetry(t *testing.T) {
	for _, change := range []string{
		strings.ReplaceAll(verifiedConfig, "verified\n", "stable\n"),
		strings.ReplaceAll(verifiedConfig, "gpg-verify=true", "gpg-verify=false"),
		strings.ReplaceAll(verifiedConfig, "dl.flathub.org", "example.org"),
	} {
		if isVerifiedRemoteConfig(change) {
			t.Fatal("foreign or unverified remote accepted")
		}
	}
	rootDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(rootDir, "data"))
	put(t, filepath.Join(rootDir, "data", "flatpak", "repo", "config"), verifiedConfig)
	t.Setenv("PATH", rootDir+":"+os.Getenv("PATH"))
	t.Setenv("FLATPAK_LOG", filepath.Join(rootDir, "calls"))
	t.Setenv("FLATPAK_VERIFIED", filepath.Join(rootDir, "verified"))
	put(t, filepath.Join(rootDir, "flatpak"), `#!/bin/sh
printf '%s\n' "$*" >> "$FLATPAK_LOG"
case "$1" in
info) exit 1;;
remote-add) exit 0;;
remote-info) if [ -f "$FLATPAK_VERIFIED" ]; then echo app/com.obsproject.Studio/x86_64/stable; else exit 1; fi;;
install) exit 0;;
esac
`)
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := runner{home: rootDir, state: rootDir, bundle: root, progress: progress{1, map[string]result{}}}
	selected := map[string][]string{"com.obsproject.Studio": {"app:obs"}}
	if err := r.installFlatpaks(selected); err == nil {
		t.Fatal("unverified app was treated as installable")
	}
	if r.progress.Steps["app:obs"].Status != "follow-up" {
		t.Fatal(r.progress)
	}
	put(t, filepath.Join(rootDir, "verified"), "")
	if err := r.installFlatpaks(selected); err != nil {
		t.Fatal(err)
	}
	if r.progress.Steps["app:obs"].Status != "completed" {
		t.Fatal(r.progress)
	}
	log, err := profile.Read(root, "calls", 8192)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(log), "install --user") != 1 {
		t.Fatalf("unexpected install calls: %s", log)
	}
}
