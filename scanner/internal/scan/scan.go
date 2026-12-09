package scan

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source"
)

type Result = engine.Inventory

type Collector struct {
	Commands execx.Runner
}

var knownApps = map[string][]string{
	"git": {"git", "Git.Git"}, "neovim": {"neovim", "Neovim.Neovim"}, "ripgrep": {"ripgrep", "BurntSushi.ripgrep.MSVC"},
	"fd": {"fd", "fd-find", "sharkdp.fd"}, "fzf": {"fzf", "junegunn.fzf"}, "tmux": {"tmux"}, "docker": {"docker", "docker.io", "Docker.DockerDesktop"},
	"gh": {"gh", "GitHub.cli"}, "jq": {"jq", "jqlang.jq"}, "lazygit": {"lazygit", "JesseDuffield.lazygit"}, "btop": {"btop", "aristocratos.btop4win"},
	"vscode": {"code", "Microsoft.VisualStudioCode", "com.visualstudio.code"}, "cursor": {"cursor", "Anysphere.Cursor"},
}

func output(ctx context.Context, commands execx.Runner, name string, args ...string) string {
	data, err := commands.Output(ctx, name, args...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
func Collect(home string) Result {
	result, _ := CollectContext(context.Background(), home)
	return result
}

func CollectContext(ctx context.Context, home string) (Result, error) {
	return (Collector{}).Scan(ctx, engine.ScanRequest{Home: home})
}

func (c Collector) Scan(ctx context.Context, req engine.ScanRequest) (Result, error) {
	commands := c.Commands
	if commands == nil {
		commands = execx.OSRunner{}
	}
	home := req.Home
	coverage := []engine.Coverage{
		{Category: "hardware", Source: runtime.GOOS, Status: "partial", Reason: "only supported hardware probes are included"},
		{Category: "applications", Source: runtime.GOOS, Status: "partial", Reason: "only detected application sources and reviewed catalog entries are included"},
		{Category: "developer-tools", Source: runtime.GOOS, Status: "partial", Reason: "only supported runtimes and project roots are scanned"},
		{Category: "repositories", Source: runtime.GOOS, Status: "partial", Reason: "only selected project roots and shallow depth are scanned"},
		{Category: "configuration", Source: runtime.GOOS, Status: "partial", Reason: "only supported desktop, terminal and allowlisted settings are scanned"},
	}
	if runtime.GOOS == "windows" {
		coverage = []engine.Coverage{{Category: "repositories", Source: runtime.GOOS, Status: "partial", Reason: "only selected project roots and shallow depth are scanned"}}
	}
	runtimes := map[string]string{}
	if runtime.GOOS != "windows" {
		runtimes = source.CollectRuntimes(ctx, commands, home, "python3")
	}
	r := Result{
		Setup: profile.Setup{Version: 1, Source: runtime.GOOS, Hardware: profile.Hardware{GPU: "unknown", Scale: 1}, Apps: []string{}, Runtimes: runtimes, Repos: []profile.Repo{}, AI: []profile.AI{}},
		Style: profile.Style{Version: 1, Mode: "dark", Bar: "top"}, Homes: []string{home},
		Coverage: coverage,
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	installed := platform(ctx, commands, &r, home)
	for _, detected := range r.DetectedApps {
		if entry, ok := apps.Match(apps.Catalog(), detected); ok {
			installed[entry.ID] = true
		}
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	r.Setup.Apps = knownAppIDs(installed)
	remoteSeen := map[string]bool{}
	pathSeen := map[string]bool{}
	for _, source := range r.Homes {
		for _, dirname := range []string{"Projects", "code", "work"} {
			base := filepath.Join(source, dirname)
			_ = filepath.WalkDir(base, func(dir string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil || !d.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(base, dir)
				if err != nil {
					return nil
				}
				depth := 0
				if rel != "." {
					depth = len(strings.Split(rel, string(filepath.Separator)))
				}
				if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
					git := func(args ...string) string { return gitOutput(ctx, commands, dir, args...) }
					remote := git("config", "--local", "--get", "remote.origin.url")
					auth := profile.RemoteAuth(remote)
					if git("status", "--porcelain") != "" {
						r.Notes = append(r.Notes, "Uncommitted changes in "+dir)
					}
					if ahead := git("rev-list", "--count", "@{upstream}..HEAD"); ahead == "" || ahead != "0" {
						r.Notes = append(r.Notes, "Check whether all commits are pushed in "+dir)
					}
					if auth == "" {
						r.Notes = append(r.Notes, "No portable origin for "+dir)
						return filepath.SkipDir
					}
					if auth == "https" {
						r.Notes = append(r.Notes, "HTTPS repository needs manual authentication and clone: "+dir)
					}
					key := repoKey(remote)
					if remoteSeen[key] {
						return filepath.SkipDir
					}
					target := "Projects/" + filepath.Base(dir)
					for suffix := 2; pathSeen[strings.ToLower(target)]; suffix++ {
						target = fmt.Sprintf("Projects/%s-%d", filepath.Base(dir), suffix)
					}
					if profile.SafePath(target) {
						remoteSeen[key] = true
						pathSeen[strings.ToLower(target)] = true
						r.Setup.Repos = append(r.Setup.Repos, profile.Repo{Remote: remote, Path: target, Branch: git("branch", "--show-current"), Auth: auth})
					}
					if rel != "." {
						return filepath.SkipDir
					}
				}
				if depth >= 3 || (rel != "." && strings.HasPrefix(d.Name(), ".")) {
					return filepath.SkipDir
				}
				return nil
			})
		}
	}
	for _, note := range r.Notes {
		seen := false
		for _, diagnostic := range r.Diagnostics {
			if diagnostic.Message == note {
				seen = true
				break
			}
		}
		if !seen {
			r.Diagnostics = append(r.Diagnostics, engine.Diagnostic{Severity: "warning", Category: "inventory", Message: note})
		}
	}
	return r, ctx.Err()
}

func knownAppIDs(installed map[string]bool) []string {
	ids := make([]string, 0, len(knownApps))
	for id, aliases := range knownApps {
		if installed[strings.ToLower(id)] {
			ids = append(ids, id)
			continue
		}
		for _, alias := range aliases {
			if installed[strings.ToLower(alias)] {
				ids = append(ids, id)
				break
			}
		}
	}
	slices.Sort(ids)
	return ids
}
func installedFrom(outputs ...string) map[string]bool {
	items := map[string]bool{}
	for _, s := range outputs {
		for _, line := range strings.Split(s, "\n") {
			for _, item := range strings.Fields(line) {
				items[strings.ToLower(item)] = true
			}
		}
	}
	return items
}

func gitOutput(ctx context.Context, commands execx.Runner, dir string, args ...string) string {
	gitArgs := append([]string{"-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}, args...)
	if runtime.GOOS == "windows" {
		if rel, ok := strings.CutPrefix(dir, `\\wsl.localhost\`); ok {
			distro, linux, ok := strings.Cut(rel, `\`)
			if ok {
				return output(ctx, commands, "wsl.exe", append([]string{"-d", distro, "--exec", "git", "--no-optional-locks", "-C", "/" + strings.ReplaceAll(linux, `\`, "/")}, gitArgs...)...)
			}
		}
	}
	return output(ctx, commands, "git", append([]string{"--no-optional-locks", "-C", dir}, gitArgs...)...)
}
func repoKey(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		host := strings.ToLower(u.Hostname())
		if port := u.Port(); port != "" && port != "22" && port != "443" {
			host += ":" + port
		}
		return host + "/" + strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	}
	server, rel, _ := strings.Cut(raw, ":")
	if _, host, ok := strings.Cut(server, "@"); ok {
		server = host
	}
	return strings.ToLower(server) + "/" + strings.TrimSuffix(strings.Trim(rel, "/"), ".git")
}
