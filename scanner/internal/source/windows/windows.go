// Package windows contains read-only Windows inventory probes.
package windows

import (
	"context"
	"path"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

// Collect appends Windows inventory to the compatibility inventory and returns
// detected application identities used by the legacy app-choice adapter.
func Collect(ctx context.Context, commands execx.Runner, result *engine.Inventory, home string) map[string]bool {
	installed := map[string]bool{}
	if ctx.Err() == nil {
		collectConfiguration(ctx, commands, result)
	}
	if ctx.Err() == nil {
		collectApplications(ctx, commands, result, home, installed)
	}
	if ctx.Err() == nil {
		collectDeveloperTools(ctx, commands, result, home)
	}
	if ctx.Err() == nil {
		collectHardware(ctx, commands, result)
	}
	if ctx.Err() == nil {
		collectWSL(ctx, commands, result)
	}
	return installed
}

func addCoverage(result *engine.Inventory, category, source, status, reason string) {
	result.Coverage = append(result.Coverage, engine.Coverage{Category: category, Source: source, Status: status, Reason: reason})
}

func addDiagnostic(result *engine.Inventory, category, message string) {
	result.Diagnostics = append(result.Diagnostics, engine.Diagnostic{Severity: "warning", Category: category, Message: message})
	result.Notes = append(result.Notes, message)
}

func normalizedInstalled(appsFound []apps.Detected) map[string]bool {
	installed := map[string]bool{}
	for _, app := range appsFound {
		for _, value := range []string{app.ID, app.Name} {
			value = strings.ToLower(strings.TrimSpace(value))
			if value != "" {
				installed[value] = true
			}
		}
		if strings.Contains(app.ID, ":") {
			_, name, _ := strings.Cut(app.ID, ":")
			installed[strings.ToLower(name)] = true
		}
	}
	return installed
}

func addCatalogMatches(appsFound []apps.Detected, installed map[string]bool) {
	catalog := apps.Catalog()
	for _, detected := range appsFound {
		if entry, ok := apps.Match(catalog, detected); ok {
			installed[strings.ToLower(entry.ID)] = true
		}
	}
}

func safeWSLHome(distro, linuxHome string) string {
	if distro == "" || distro == "." || distro == ".." || strings.ContainsAny(distro, `/\:`) || !strings.HasPrefix(linuxHome, "/home/") || strings.Contains(linuxHome, "..") {
		return ""
	}
	return `\\wsl.localhost\` + distro + strings.ReplaceAll(path.Clean(linuxHome), "/", `\`)
}
