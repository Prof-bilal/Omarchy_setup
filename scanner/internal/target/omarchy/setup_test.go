//go:build linux

package omarchy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

func put(t *testing.T, name, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(value), 0700); err != nil {
		t.Fatal(err)
	}
}
func TestStageAndRollback(t *testing.T) {
	work := t.TempDir()
	home := filepath.Join(work, "home")
	source := filepath.Join(work, "cidata")
	state := filepath.Join(home, ".local/state/omarchy-setup")
	put(t, filepath.Join(source, "style_profile.json"), `{"schema_version":1,"mode":"dark","bar_position":"bottom","wallpaper_file":"backgrounds/wall.png"}`)
	put(t, filepath.Join(source, "backgrounds/wall.png"), "fixture wallpaper")
	put(t, filepath.Join(source, "unexpected.sh"), "this file must never be copied")
	put(t, filepath.Join(home, ".local/state/omarchy/current/theme.name"), "original\n")
	shell := filepath.Join(home, appearanceFiles[0])
	original := `{"bar":{"position":"top","id":"omarchy.bar"}}`
	put(t, shell, original)
	prefix := filepath.Join(work, "runtime")
	put(t, filepath.Join(prefix, "themes/tokyo-night/colors.toml"), "mode = \"dark\"\n")
	bin := filepath.Join(work, "bin")
	log := filepath.Join(work, "theme.log")
	t.Setenv("OMARCHY_PATH", prefix)
	t.Setenv("THEME_TEST_LOG", log)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	put(t, filepath.Join(bin, "omarchy-theme-set"), "#!/bin/sh\nprintf '%s\\n' \"$1\" >> \"$THEME_TEST_LOG\"\n")
	if err := os.MkdirAll(filepath.Dir(state), 0700); err != nil {
		t.Fatal(err)
	}
	if err := Stage(source, state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, "unexpected.sh")); !os.IsNotExist(err) {
		t.Fatal("unexpected file staged")
	}
	root, err := os.OpenRoot(state)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	style, err := profile.Decode[profile.Style](root, "style_profile.json")
	if err != nil {
		t.Fatal(err)
	}
	r := runner{home: home, state: state, bundle: root, style: style, progress: progress{1, map[string]result{}}}
	if err := r.appearance(); err != nil {
		t.Fatal(err)
	}
	if err := r.appearance(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(shell); !strings.Contains(string(data), "\"bottom\"") {
		t.Fatal("bar position not applied")
	}
	if err := r.rollback(); err != nil {
		t.Fatal(err)
	}
	if err := r.appearance(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(shell); string(data) != original {
		t.Fatal("bar configuration not restored")
	}
	if data, _ := os.ReadFile(log); string(data) != "omarchy-setup-migrated\noriginal\n" {
		t.Fatalf("unexpected theme calls: %s", data)
	}
}

func TestStageLegacyV1Fixture(t *testing.T) {
	source := filepath.Join("..", "..", "..", "testdata", "legacy-v1", "omarchy-setup")
	dest := filepath.Join(t.TempDir(), "staged")
	if err := Stage(source, dest); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"setup_profile.json", "style_profile.json", "app_plan.json", "backgrounds/wallpaper.png"} {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(name))); err != nil {
			t.Errorf("legacy bundle file %s was not staged: %v", name, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dest, "backgrounds", "wallpaper.png"))
	if err != nil || string(data) != "legacy-v1-wallpaper-fixture\n" {
		t.Fatalf("legacy wallpaper changed: %q, %v", data, err)
	}
}

func TestStageRejectsLinkedWallpaper(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	put(t, filepath.Join(source, "style_profile.json"), `{"schema_version":1,"mode":"dark","bar_position":"top","wallpaper_file":"backgrounds/wall.png"}`)
	external := filepath.Join(dir, "external")
	put(t, filepath.Join(external, "wall.png"), "fixture")
	if err := os.Symlink(external, filepath.Join(source, "backgrounds")); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "staged")
	if err := Stage(source, dest); err == nil {
		t.Fatal("symlinked wallpaper accepted")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("invalid bundle was published")
	}
}

func TestRetrySkipsCompletedRuntime(t *testing.T) {
	work := t.TempDir()
	state := filepath.Join(work, "state")
	bin := filepath.Join(work, "bin")
	log := filepath.Join(work, "mise.log")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("MISE_TEST_LOG", log)
	t.Setenv("MISE_TEST_READY", filepath.Join(work, "ready"))
	put(t, filepath.Join(bin, "nmcli"), "#!/bin/sh\necho connected\n")
	put(t, filepath.Join(bin, "mise"), "#!/bin/sh\nprintf '%s\\n' \"$2\" >> \"$MISE_TEST_LOG\"\n[ \"$2\" != python@3.12.0 ] || [ -f \"$MISE_TEST_READY\" ]\n")
	root, err := os.OpenRoot(state)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := runner{home: work, state: state, bundle: root, setup: &profile.Setup{Runtimes: map[string]string{"node": "22.0.0", "python": "3.12.0"}}, progress: progress{1, map[string]result{}}}
	if err := r.installRuntimes(); err == nil {
		t.Fatal("expected first Python install to fail")
	}
	if r.progress.Steps["runtime:python@3.12.0"].Status != "failed" {
		t.Fatal("runtime failure was not recorded")
	}
	put(t, filepath.Join(work, "ready"), "")
	if err := r.installRuntimes(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(log); string(data) != "node@22.0.0\npython@3.12.0\npython@3.12.0\n" {
		t.Fatalf("unexpected install calls: %s", data)
	}
}
