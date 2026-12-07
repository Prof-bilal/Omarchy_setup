package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/macos"
)

func platform(ctx context.Context, commands execx.Runner, result *Result, home string) map[string]bool {
	snapshot := macos.Collect(ctx, commands, home)
	result.SourceVersion = snapshot.OSVersion
	result.Setup.Hardware.GPU = snapshot.GPU
	result.Setup.Hardware.Scale = float64(snapshot.Scale)
	result.Style.Mode = snapshot.ThemeMode
	result.Style.Bar = snapshot.BarPosition
	result.Style.Font, result.Style.FontSize = snapshot.Font, snapshot.FontSize
	if root, err := os.OpenRoot(home); err == nil {
		defer root.Close()
		for _, dir := range []string{".config/ghostty", "Library/Application Support/com.mitchellh.ghostty"} {
			for _, name := range []string{"config.ghostty", "config"} {
				data, err := profile.Read(root, filepath.ToSlash(filepath.Join(dir, name)), 1<<20)
				if err == nil {
					style := result.Style
					linuxTerminal(string(data), "ghostty", &style)
					if style.Validate() == nil {
						result.Style = style
					}
					break
				}
			}
		}
	}
	result.Wallpaper = snapshot.Wallpaper
	result.DetectedApps = snapshot.Apps
	result.Notes = append(result.Notes, snapshot.Notes...)

	installed := map[string]bool{}
	catalog := apps.Catalog()
	for _, detected := range snapshot.Apps {
		if formula, ok := strings.CutPrefix(detected.ID, "brew:"); ok && formula != "" {
			installed[strings.ToLower(formula)] = true
		}
		if entry, ok := apps.Match(catalog, detected); ok {
			installed[entry.ID] = true
		}
	}
	return installed
}
