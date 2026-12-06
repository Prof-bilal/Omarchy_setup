//go:build windows

package scan

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	sourcewindows "github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/windows"
)

func platform(ctx context.Context, commands execx.Runner, result *Result, home string) map[string]bool {
	installed := sourcewindows.Collect(ctx, commands, result, home)
	local := os.Getenv("LOCALAPPDATA")
	terminals := []string{
		filepath.Join(local, "Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(local, "Packages", "Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(local, "Microsoft", "Windows Terminal", "settings.json"),
	}
	for _, name := range terminals {
		if data, err := os.ReadFile(name); err == nil && windowsTerminal(data, &result.Style) {
			break
		}
	}
	return installed
}
