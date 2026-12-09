//go:build linux

package scan

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func platform(ctx context.Context, commands execx.Runner, r *Result, home string) map[string]bool {
	r.ThemeName = currentThemeName(home)
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	key := "picture-uri"
	if strings.Contains(output(ctx, commands, "gsettings", "get", "org.gnome.desktop.interface", "color-scheme"), "prefer-dark") {
		key = "picture-uri-dark"
	}
	if strings.Contains(desktop, "gnome") || strings.Contains(desktop, "unity") {
		if key == "picture-uri" {
			r.Style.Mode = "light"
		}
		raw := strings.Trim(output(ctx, commands, "gsettings", "get", "org.gnome.desktop.background", key), "'")
		if parsed, err := url.Parse(raw); err == nil && parsed.Scheme == "file" {
			r.Wallpaper = parsed.Path
		}
		font := strings.Trim(output(ctx, commands, "gsettings", "get", "org.gnome.desktop.interface", "monospace-font-name"), "'")
		if family, size, ok := strings.Cut(font, " "); ok {
			fields := strings.Fields(size)
			if len(fields) > 0 {
				r.Style.FontSize, _ = strconv.ParseFloat(fields[len(fields)-1], 64)
			}
			if r.Style.FontSize > 0 {
				r.Style.Font = strings.TrimSpace(font[:strings.LastIndex(font, " ")])
			} else {
				r.Style.Font = family
			}
		}
	}
	if strings.Contains(desktop, "kde") {
		data, _ := os.ReadFile(filepath.Join(home, ".config", "kdeglobals"))
		for _, line := range strings.Split(string(data), "\n") {
			if color, ok := strings.CutPrefix(line, "ColorScheme="); ok && !strings.Contains(strings.ToLower(color), "dark") {
				r.Style.Mode = "light"
			}
			if font, ok := strings.CutPrefix(line, "fixed="); ok {
				r.Style.Font, _, _ = strings.Cut(font, ",")
			}
		}
	}
	if r.Wallpaper == "" && strings.Contains(desktop, "kde") {
		data, _ := os.ReadFile(filepath.Join(home, ".config", "plasma-org.kde.plasma.desktop-appletsrc"))
		for _, line := range strings.Split(string(data), "\n") {
			if raw, ok := strings.CutPrefix(line, "Image="); ok {
				if parsed, err := url.Parse(raw); err == nil && parsed.Scheme == "file" {
					r.Wallpaper = parsed.Path
					break
				}
			}
		}
	}
	if r.Wallpaper == "" && strings.Contains(desktop, "hyprland") {
		data, _ := os.ReadFile(filepath.Join(home, ".config", "hypr", "hyprpaper.conf"))
		for _, line := range strings.Split(string(data), "\n") {
			key, value, ok := strings.Cut(line, "=")
			if !ok || strings.TrimSpace(key) != "wallpaper" {
				continue
			}
			if _, file, ok := strings.Cut(value, ","); ok {
				file = strings.Trim(strings.TrimSpace(file), "\"'")
				if tail, ok := strings.CutPrefix(file, "~/"); ok {
					file = filepath.Join(home, tail)
				}
				if filepath.IsAbs(file) {
					r.Wallpaper = file
					break
				}
			}
		}
	}
	if r.Wallpaper == "" && strings.Contains(desktop, "sway") {
		data, _ := os.ReadFile(filepath.Join(home, ".config", "sway", "config"))
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 5 && fields[0] == "output" && (fields[2] == "bg" || fields[2] == "background") {
				file := strings.Trim(fields[3], "\"'")
				if tail, ok := strings.CutPrefix(file, "~/"); ok {
					file = filepath.Join(home, tail)
				}
				if filepath.IsAbs(file) {
					r.Wallpaper = file
					break
				}
			}
		}
	}
	if raw := os.Getenv("GDK_SCALE"); raw != "" {
		if scale, err := strconv.ParseFloat(raw, 64); err == nil && scale >= 1 && scale <= 4 {
			r.Setup.Hardware.Scale = scale
		}
	}
	devices := strings.ToLower(output(ctx, commands, "lspci"))
	for _, line := range strings.Split(devices, "\n") {
		if !strings.Contains(line, "vga") && !strings.Contains(line, "3d controller") {
			continue
		}
		switch {
		case strings.Contains(line, "nvidia"):
			r.Setup.Hardware.GPU = "nvidia"
		case strings.Contains(line, "amd"):
			r.Setup.Hardware.GPU = "amd"
		case strings.Contains(line, "intel"):
			r.Setup.Hardware.GPU = "intel"
		}
	}
	secure := "unknown"
	files, _ := filepath.Glob("/sys/firmware/efi/efivars/SecureBoot-*")
	if len(files) > 0 {
		if data, err := os.ReadFile(files[0]); err == nil && len(data) == 5 {
			if data[4] == 1 {
				secure = "enabled"
			} else {
				secure = "disabled"
			}
		}
	}
	r.Notes = append(r.Notes, "Secure Boot: "+secure+" (check the custom ISO signing requirements before booting)")
	r.Notes = append(r.Notes, "Storage mode: "+storageMode(devices))
	config := filepath.Join(home, ".config")
	if pref := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(pref) {
		config = pref
	}
	for _, terminal := range []struct{ kind, file string }{
		{"ghostty", "ghostty/config"}, {"kitty", "kitty/kitty.conf"}, {"alacritty", "alacritty/alacritty.toml"},
	} {
		if data, err := os.ReadFile(filepath.Join(config, terminal.file)); err == nil {
			linuxTerminal(string(data), terminal.kind, &r.Style)
			break
		}
	}
	for _, configFile := range []string{"waybar/config.jsonc", "waybar/config"} {
		if data, err := os.ReadFile(filepath.Join(config, configFile)); err == nil {
			var bar struct{ Position string }
			if json.Unmarshal(jsonc(data), &bar) == nil && (bar.Position == "top" || bar.Position == "bottom") {
				r.Style.Bar = bar.Position
			}
			break
		}
	}
	packages := []struct{ source, label, output string }{
		{"pacman", "Pacman", output(ctx, commands, "pacman", "-Qqe")},
		{"apt", "APT", output(ctx, commands, "apt-mark", "showmanual")},
		{"dnf", "DNF", output(ctx, commands, "dnf", "repoquery", "--userinstalled", "--qf", "%{name}")},
		{"flatpak", "Flatpak", output(ctx, commands, "flatpak", "list", "--app", "--columns=application")},
	}
	installed := map[string]bool{}
	seen := map[string]bool{}
	for _, group := range packages {
		for _, name := range strings.Fields(group.output) {
			installed[strings.ToLower(name)] = true
			id := group.source + ":" + name
			if seen[id] {
				continue
			}
			seen[id] = true
			app := apps.Detected{ID: id, Name: name, Publisher: group.label}
			if entry, ok := apps.Match(apps.Catalog(), app); ok {
				app.Name = entry.Name
			}
			r.DetectedApps = append(r.DetectedApps, app)
		}
	}
	return installed
}

func currentThemeName(home string) string {
	data, err := os.ReadFile(filepath.Join(home, ".local/state/omarchy/current/theme.name"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func storageMode(devices string) string {
	for _, line := range strings.Split(strings.ToLower(devices), "\n") {
		if !strings.Contains(line, "sata controller") && !strings.Contains(line, "raid bus controller") && !strings.Contains(line, "ahci") {
			continue
		}
		if strings.Contains(line, "raid") {
			return "RAID controller detected"
		}
		if strings.Contains(line, "ahci") {
			return "AHCI controller detected"
		}
	}
	return "unknown"
}
