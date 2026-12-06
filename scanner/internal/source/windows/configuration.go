package windows

import (
	"context"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func collectConfiguration(ctx context.Context, commands execx.Runner, result *engine.Inventory) {
	var failed bool
	registry := func(key, name string) string {
		if ctx.Err() != nil {
			failed = true
			return ""
		}
		text, err := output(ctx, commands, "reg", "query", key, "/v", name)
		if err != nil {
			failed = true
			return ""
		}
		for _, line := range strings.Split(text, "\n") {
			fields := strings.Fields(strings.TrimSpace(line))
			if len(fields) >= 3 && strings.EqualFold(fields[0], name) {
				_, value, _ := strings.Cut(line, fields[1])
				return strings.TrimSpace(value)
			}
		}
		return ""
	}
	result.Wallpaper = registry(`HKCU\Control Panel\Desktop`, "WallPaper")
	if dpi, err := strconv.ParseInt(registry(`HKCU\Control Panel\Desktop`, "LogPixels"), 0, 64); err == nil && dpi >= 96 && dpi <= 384 {
		result.Setup.Hardware.Scale = float64(dpi) / 96
	}
	if registry(`HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme") == "0x1" {
		result.Style.Mode = "light"
	}
	status, reason := "complete", "supported registry settings were checked"
	if failed {
		status, reason = "partial", "one or more Windows registry queries were unavailable"
		addDiagnostic(result, "configuration", reason)
	}
	addCoverage(result, "configuration", "windows", status, reason)
}
