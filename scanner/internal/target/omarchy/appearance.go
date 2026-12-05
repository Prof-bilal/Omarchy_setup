//go:build linux

package omarchy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

var appearanceFiles = []string{".config/omarchy/shell.json", ".config/hypr/monitors.lua", ".config/foot/foot.ini"}

type snapshot struct {
	Theme string          `json:"theme"`
	Files map[string]bool `json:"files"`
}

func (r *runner) snapshot() (snapshot, error) {
	name := filepath.Join(r.state, "backup", "snapshot.json")
	data, err := os.ReadFile(name)
	var snap snapshot
	if err == nil {
		err := json.Unmarshal(data, &snap)
		return snap, err
	}
	if !errors.Is(err, os.ErrNotExist) {
		return snap, err
	}
	current, err := os.ReadFile(filepath.Join(r.home, ".local/state/omarchy/current/theme.name"))
	if err != nil {
		return snap, err
	}
	snap = snapshot{strings.TrimSpace(string(current)), map[string]bool{}}
	if !profile.SafePath(snap.Theme) || strings.Contains(snap.Theme, "/") {
		return snap, errors.New("invalid current theme")
	}
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return snap, err
	}
	for _, rel := range appearanceFiles {
		err := copyFile(filepath.Join(r.home, rel), filepath.Join(r.state, "backup", filepath.Base(rel)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return snap, err
		}
		snap.Files[rel] = err == nil
	}
	return snap, profile.WriteJSON(name, snap)
}
func (r *runner) appearance() error {
	if err := r.context().Err(); err != nil {
		return err
	}
	key := "appearance"
	if r.done(key) || r.progress.Steps[key].Status == "rolled_back" || r.style == nil && (r.setup == nil || r.setup.Hardware.Scale == 1) {
		return nil
	}
	if err := r.applyAppearance(); err != nil {
		return errors.Join(err, r.record(key, "failed", "appearance could not be applied"))
	}
	return r.record(key, "completed", "")
}
func (r *runner) applyAppearance() error {
	snap, err := r.snapshot()
	if err != nil {
		return err
	}
	if r.style != nil {
		if err := r.context().Err(); err != nil {
			return err
		}
		if err := r.theme(snap.Theme); err != nil {
			return err
		}
		if err := r.context().Err(); err != nil {
			return err
		}
		shell := filepath.Join(r.home, appearanceFiles[0])
		data, err := os.ReadFile(shell)
		config := map[string]any{"version": 1}
		if err == nil {
			if err := json.Unmarshal(data, &config); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if config == nil {
			return errors.New("invalid shell settings")
		}
		bar, ok := config["bar"].(map[string]any)
		if !ok {
			if config["bar"] != nil {
				return errors.New("invalid shell bar settings")
			}
			bar = map[string]any{}
		}
		bar["position"] = r.style.Bar
		config["bar"] = bar
		if err := profile.WriteJSON(shell, config); err != nil {
			return err
		}
		_ = r.quiet("omarchy-shell", "shell", "reloadConfig")
		if err := r.terminalFont(r.style.Font); err != nil {
			return err
		}
	}
	if r.setup != nil && r.setup.Hardware.Scale > 1 {
		if err := r.quiet("omarchy-hyprland-monitor-scaling", strconv.FormatFloat(r.setup.Hardware.Scale, 'f', -1, 64)); err != nil {
			return err
		}
	}
	return nil
}
func (r *runner) theme(original string) error {
	themes := filepath.Join(r.home, ".config/omarchy/themes")
	const name = "omarchy-setup-migrated"
	dest := filepath.Join(themes, name)
	marker := filepath.Join(dest, ".omarchy-setup")
	if _, err := os.Lstat(dest); err == nil {
		if _, err := os.Stat(marker); err != nil {
			return errors.New("migration theme name is already in use")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	base := original
	switch {
	case r.style.Mode == "light":
		base = "catppuccin-latte"
	case r.style.Mode == "dark":
		base = "tokyo-night"
	}
	themeRoot := os.Getenv("OMARCHY_PATH")
	if themeRoot == "" {
		themeRoot = "/usr/share/omarchy"
	}
	dir := filepath.Join(themeRoot, "themes", base)
	template, err := os.ReadFile(filepath.Join(dir, "colors.toml"))
	if err != nil {
		return err
	}
	palette := map[string]string{"mode": r.style.Mode}
	for key, value := range r.style.Palette {
		switch key {
		case "bg":
			key = "background"
		case "fg":
			key = "foreground"
		}
		palette[key] = value
	}
	// Replace template values by key so TOML never contains duplicate assignments.
	lines := strings.Split(string(template), "\n")
	for i, line := range lines {
		key, _, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if ok && palette[key] != "" {
			lines[i] = key + " = " + strconv.Quote(palette[key])
			delete(palette, key)
		}
	}
	keys := make([]string, 0, len(palette))
	for key := range palette {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		lines = append(lines, key+" = "+strconv.Quote(palette[key]))
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	if err := atomicFile(marker, nil); err != nil {
		return err
	}
	if err := atomicFile(filepath.Join(dest, "colors.toml"), []byte(strings.Join(lines, "\n"))); err != nil {
		return err
	}
	if r.style.Mode == "light" {
		if err := atomicFile(filepath.Join(dest, "light.mode"), nil); err != nil {
			return err
		}
	}
	if r.style.Wallpaper != "" {
		data, err := profile.Read(r.bundle, r.style.Wallpaper, profile.MaxWallpaper)
		if err != nil {
			return err
		}
		if err := atomicFile(filepath.Join(dest, r.style.Wallpaper), data); err != nil {
			return err
		}
	} else if backgrounds, err := os.ReadDir(filepath.Join(dir, "backgrounds")); err == nil {
		for _, entry := range backgrounds {
			if entry.Type().IsRegular() {
				if err := copyFile(filepath.Join(dir, "backgrounds", entry.Name()), filepath.Join(dest, "backgrounds", entry.Name())); err != nil {
					return err
				}
				break
			}
		}
	}
	return r.quiet("omarchy-theme-set", name)
}
func (r *runner) rollback() error {
	if err := r.context().Err(); err != nil {
		return err
	}
	data, err := profile.Read(r.bundle, "backup/snapshot.json", 1<<20)
	if err != nil {
		return err
	}
	var snap snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	if !profile.SafePath(snap.Theme) || strings.Contains(snap.Theme, "/") {
		return errors.New("invalid theme backup")
	}
	if err := r.quiet("omarchy-theme-set", snap.Theme); err != nil {
		return err
	}
	for _, rel := range appearanceFiles {
		if err := r.context().Err(); err != nil {
			return err
		}
		dest := filepath.Join(r.home, rel)
		if snap.Files[rel] {
			err = copyFile(filepath.Join(r.state, "backup", filepath.Base(rel)), dest)
		} else {
			err = os.Remove(dest)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		}
		if err != nil {
			return err
		}
	}
	_ = r.quiet("omarchy-shell", "shell", "reloadConfig")
	_ = r.quiet("hyprctl", "reload")
	return r.record("appearance", "rolled_back", "")
}

func (r *runner) terminalFont(font string) error {
	if r.style == nil || font == "" || r.style.FontSize <= 0 || strings.ContainsAny(font, "\r\n=:;[]#") || !r.installedFont(font) {
		return nil
	}
	if r.progress.Steps["appearance"].Status == "rolled_back" {
		return nil
	}
	foot := filepath.Join(r.home, appearanceFiles[2])
	cfg, err := os.ReadFile(foot)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	const marker = "# omarchy-setup font\n"
	if old, ok := strings.CutPrefix(string(cfg), marker); ok {
		_, tail, _ := strings.Cut(old, "\n")
		cfg = []byte(tail)
	}
	return atomicFile(foot, []byte(fmt.Sprintf("%sfont=%s:size=%g\n%s", marker, font, r.style.FontSize, cfg)))
}

func (r *runner) installedFont(font string) bool {
	output, err := r.processRunner().Output(r.context(), "fc-list", "--format", "%{family}\n", font)
	return err == nil && len(strings.TrimSpace(string(output))) > 0
}
