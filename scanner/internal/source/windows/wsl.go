package windows

import (
	"context"
	"os"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func collectWSL(ctx context.Context, commands execx.Runner, result *engine.Inventory) {
	collectWSLWithStat(ctx, commands, result, func(name string) error {
		_, err := os.Stat(name)
		return err
	})
}

func collectWSLWithStat(ctx context.Context, commands execx.Runner, result *engine.Inventory, stat func(string) error) {
	distros, err := output(ctx, commands, "wsl.exe", "--list", "--quiet")
	if err != nil {
		reason := "WSL distribution inventory was unavailable"
		addCoverage(result, "wsl", "windows", "unavailable", reason)
		addDiagnostic(result, "wsl", reason)
		return
	}
	defaultDistro, _ := output(ctx, commands, "wsl.exe", "--exec", "printenv", "WSL_DISTRO_NAME")
	var found []string
	preferred := ""
	for _, distro := range strings.Split(windowsText([]byte(distros)), "\n") {
		if ctx.Err() != nil {
			return
		}
		distro = strings.TrimSpace(strings.Trim(distro, "\x00"))
		if distro == "" || strings.ContainsAny(distro, `/\:`) || strings.HasPrefix(strings.ToLower(distro), "docker-desktop") {
			continue
		}
		linuxHome, probeErr := output(ctx, commands, "wsl.exe", "-d", distro, "--exec", "printenv", "HOME")
		candidate := safeWSLHome(distro, linuxHome)
		if probeErr == nil && candidate != "" {
			if statErr := stat(candidate); statErr == nil {
				found = append(found, candidate)
				if strings.EqualFold(distro, defaultDistro) {
					preferred = candidate
				}
				addCoverage(result, "wsl", "wsl:"+distro, "complete", "distribution home was reachable")
				continue
			}
		}
		addCoverage(result, "wsl", "wsl:"+distro, "unavailable", "distribution home was not reachable")
		addDiagnostic(result, "wsl", "WSL distribution "+distro+" was not reachable")
	}
	if len(found) == 0 {
		addCoverage(result, "wsl", "windows", "partial", "no reachable user home was found in listed WSL distributions")
		return
	}
	if preferred != "" {
		for i, home := range found {
			if strings.EqualFold(home, preferred) {
				copy(found[1:i+1], found[0:i])
				found[0] = home
				break
			}
		}
	}
	result.Homes = append(result.Homes, found...)
	addCoverage(result, "wsl", "windows", "partial", "reachable WSL user homes are scanned as separate homes; unsupported distributions are omitted")
}
