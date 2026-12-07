package macos

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func probeConfiguration(ctx context.Context, commands execx.Runner, home string, snap *Snapshot) {
	if commands == nil {
		return
	}
	if out, err := commands.Output(ctx, "defaults", "read", "-g", "AppleInterfaceStyle"); err == nil && strings.EqualFold(strings.TrimSpace(string(out)), "Dark") {
		snap.ThemeMode = "dark"
	} else {
		snap.ThemeMode = "light"
	}

	if out, err := commands.Output(ctx, "defaults", "read", "com.apple.dock", "orientation"); err == nil {
		if strings.EqualFold(strings.TrimSpace(string(out)), "bottom") {
			snap.BarPosition = "bottom"
		}
	}

	if home != "" {
		probeWallpaper(ctx, commands, home, snap)
		probeTerminal(ctx, commands, home, snap)
	}
}

func probeWallpaper(ctx context.Context, commands execx.Runner, home string, snap *Snapshot) {
	support := filepath.Join(home, "Library", "Application Support")
	index := filepath.Join(support, "com.apple.wallpaper", "Store", "Index.plist")
	var raw []byte
	var err error
	if info, statErr := os.Lstat(index); os.IsNotExist(statErr) {
		db := filepath.Join(support, "Dock", "desktoppicture.db")
		info, err := os.Lstat(db)
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		raw, err = commands.Output(ctx, "sqlite3", "-readonly", db, "SELECT value FROM data ORDER BY rowid DESC LIMIT 1")
		if err != nil {
			return
		}
	} else if statErr == nil && info.Mode().IsRegular() {
		raw, err = commands.Output(ctx, "plutil", "-extract", "AllSpacesAndDisplays.Desktop.Content.Choices.0.Files.0.relative", "raw", "-o", "-", index)
		if err != nil {
			return
		}
	}
	value := strings.TrimSpace(string(raw))
	if strings.HasPrefix(value, "file:") {
		u, err := url.Parse(value)
		if err != nil || (u.Host != "" && u.Host != "localhost") || u.RawQuery != "" || u.Fragment != "" {
			return
		}
		value = u.Path
	}
	if !filepath.IsAbs(value) || strings.ContainsAny(value, "\x00\r\n") {
		return
	}
	switch strings.ToLower(filepath.Ext(value)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		snap.Wallpaper = value
	case ".heic":
		snap.Notes = append(snap.Notes, "Active macOS wallpaper is HEIC, which is unsupported for direct Omarchy wallpaper export.")
	}
}

func probeTerminal(ctx context.Context, commands execx.Runner, home string, snap *Snapshot) {
	prefs := filepath.Join(home, "Library", "Preferences")
	if raw, err := commands.Output(ctx, "plutil", "-extract", "Default Window Settings", "raw", "-o", "-", filepath.Join(prefs, "com.apple.Terminal.plist")); err == nil {
		if name := apps.Label(string(raw)); name != "" {
			snap.Notes = append(snap.Notes, "Terminal.app default profile: "+name)
		}
	}
	iterm := filepath.Join(prefs, "com.googlecode.iterm2.plist")
	if raw, err := commands.Output(ctx, "plutil", "-extract", "Default Bookmark Guid", "raw", "-o", "-", iterm); err == nil && strings.TrimSpace(string(raw)) != "" {
		snap.Notes = append(snap.Notes, "iTerm2 default profile detected; profile settings require manual review.")
		// A profile GUID is an identity, so inspect the default's font rather than the first profile.
		for i := 0; i < 32 && ctx.Err() == nil; i++ {
			prefix := "New Bookmarks." + strconv.Itoa(i) + "."
			id, err := commands.Output(ctx, "plutil", "-extract", prefix+"Guid", "raw", "-o", "-", iterm)
			if err != nil {
				break
			}
			if strings.TrimSpace(string(id)) == strings.TrimSpace(string(raw)) {
				font, err := commands.Output(ctx, "plutil", "-extract", prefix+"Normal Font", "raw", "-o", "-", iterm)
				if err == nil {
					value := strings.TrimSpace(string(font))
					split := strings.LastIndexByte(value, ' ')
					if split > 0 && len(value[:split]) <= 128 && !strings.ContainsAny(value[:split], "\x00\r\n") {
						if size, err := strconv.ParseFloat(value[split+1:], 64); err == nil && size > 0 && size <= 100 {
							snap.Font, snap.FontSize = value[:split], size
						}
					}
				}
				break
			}
		}
	}
}
