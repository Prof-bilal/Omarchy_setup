package source

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

var runtimeVersion = regexp.MustCompile(`[0-9]+\.[0-9]+(\.[0-9]+)?`)

// CollectRuntimes reads supported version-manager declarations and probes
// installed runtimes. pythonCommand is platform-specific (python or python3).
func CollectRuntimes(ctx context.Context, commands execx.Runner, home, pythonCommand string) map[string]string {
	versions := map[string]string{}
	for _, config := range []string{".mise.toml", ".tool-versions"} {
		if ctx.Err() != nil {
			return versions
		}
		data, _ := os.ReadFile(filepath.Join(home, config))
		inTools := config == ".tool-versions"
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
			if strings.HasPrefix(line, "[") {
				inTools = line == "[tools]"
				continue
			}
			if !inTools {
				continue
			}
			fields := strings.Fields(strings.ReplaceAll(line, "=", " "))
			if len(fields) < 2 {
				continue
			}
			tool := strings.Trim(fields[0], "\"'")
			if tool == "nodejs" {
				tool = "node"
			}
			if tool == "golang" {
				tool = "go"
			}
			version := strings.Trim(fields[1], "\"'")
			if supportedRuntime(tool) && versions[tool] == "" && runtimeVersion.FindString(version) == version {
				versions[tool] = version
			}
		}
	}
	commandsByTool := map[string][]string{
		"node": {"node", "--version"}, "python": {pythonCommand, "--version"},
		"go": {"go", "version"}, "rust": {"rustc", "--version"},
	}
	for tool, args := range commandsByTool {
		if ctx.Err() != nil {
			return versions
		}
		if versions[tool] != "" || args[0] == "" {
			continue
		}
		commandCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		data, err := commands.Output(commandCtx, args[0], args[1:]...)
		cancel()
		if err == nil {
			if version := runtimeVersion.FindString(string(data)); version != "" {
				versions[tool] = version
			}
		}
	}
	return versions
}

func supportedRuntime(tool string) bool {
	switch tool {
	case "node", "python", "go", "rust":
		return true
	default:
		return false
	}
}
