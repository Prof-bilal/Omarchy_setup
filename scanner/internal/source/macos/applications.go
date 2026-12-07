package macos

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

var masApplication = regexp.MustCompile(`^([0-9]+)[ \t]+(.+?)(?:[ \t]+\([^()]+\))?$`)

func probeApplications(ctx context.Context, commands execx.Runner, home string, snap *Snapshot) {
	seen := map[string]bool{}
	add := func(d apps.Detected) {
		if d.ID == "" || seen[d.ID] {
			return
		}
		seen[d.ID] = true
		snap.Apps = append(snap.Apps, d)
	}

	if commands != nil {
		if out, err := commands.Output(ctx, "brew", "info", "--json=v2", "--installed"); err == nil {
			var brew struct {
				Formulae []struct {
					Name string `json:"name"`
				} `json:"formulae"`
				Casks []struct {
					Token string   `json:"token"`
					Name  []string `json:"name"`
				} `json:"casks"`
			}
			if json.Unmarshal(out, &brew) == nil {
				for _, f := range brew.Formulae {
					add(apps.Detected{ID: "brew:" + f.Name, Name: f.Name, Publisher: "Homebrew"})
				}
				for _, c := range brew.Casks {
					name := c.Token
					if len(c.Name) > 0 && c.Name[0] != "" {
						name = c.Name[0]
					}
					add(apps.Detected{ID: "cask:" + c.Token, Name: name, Publisher: "Homebrew Cask"})
				}
			}
		}
		if out, err := commands.Output(ctx, "mas", "list"); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if match := masApplication.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
					add(apps.Detected{ID: "mas:" + match[1], Name: match[2], Publisher: "Mac App Store"})
				}
			}
		}
	}

	appDirs := []string{"/Applications"}
	if home != "" {
		appDirs = append(appDirs, filepath.Join(home, "Applications"))
	}
	for _, dir := range appDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".app") {
				continue
			}
			plistPath := filepath.Join(dir, entry.Name(), "Contents", "Info.plist")
			if commands == nil {
				continue
			}
			out, err := commands.Output(ctx, "plutil", "-convert", "json", "-o", "-", plistPath)
			if err != nil {
				continue
			}
			var info struct {
				BundleID   string `json:"CFBundleIdentifier"`
				BundleName string `json:"CFBundleName"`
				Display    string `json:"CFBundleDisplayName"`
			}
			if json.Unmarshal(out, &info) != nil || info.BundleID == "" {
				continue
			}
			name := info.Display
			if name == "" {
				name = info.BundleName
			}
			if name == "" {
				name = strings.TrimSuffix(entry.Name(), ".app")
			}
			add(apps.Detected{ID: "bundle:" + info.BundleID, Name: name})
		}
	}
	slices.SortFunc(snap.Apps, func(a, b apps.Detected) int { return strings.Compare(a.ID, b.ID) })
}
