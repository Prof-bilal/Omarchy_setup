package manifest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

// FromLegacy maps only source-neutral values from the Omarchy setup bundle.
// Target appearance, app routes, and encrypted contents are represented as omissions.
func FromLegacy(setup profile.Setup, style *profile.Style, appPlan *apps.Plan) (Manifest, error) {
	if err := setup.Validate(); err != nil {
		return Manifest{}, fmt.Errorf("invalid legacy setup profile: %w", err)
	}
	if style != nil {
		if err := style.Validate(); err != nil {
			return Manifest{}, fmt.Errorf("invalid legacy style profile: %w", err)
		}
	}
	if appPlan != nil {
		if err := appPlan.Validate(); err != nil {
			return Manifest{}, fmt.Errorf("invalid legacy app plan: %w", err)
		}
	}
	bundleID, err := NewBundleID()
	if err != nil {
		return Manifest{}, err
	}
	m := Manifest{
		Format: Format, SchemaVersion: SchemaVersion, BundleID: bundleID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Source:    Source{OS: setup.Source, ScannerVersion: "legacy", Scopes: []string{"legacy-user"}},
		Inventory: Inventory{
			Hardware: []HardwareFact{
				{ID: "hardware:gpu", Kind: "gpu", Value: setup.Hardware.GPU, Confidence: "observed", Source: "legacy-setup-profile"},
				{ID: "hardware:display-scale", Kind: "display-scale", Value: strconv.FormatFloat(setup.Hardware.Scale, 'f', -1, 64), Confidence: "observed", Source: "legacy-setup-profile"},
			},
			Applications: []Application{}, DeveloperTools: []DeveloperTool{}, Repositories: []Repository{}, Settings: []Setting{},
		},
		Coverage: []Coverage{
			{Category: "hardware", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
			{Category: "applications", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
			{Category: "developer-tools", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
			{Category: "repositories", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
			{Category: "files", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
			{Category: "settings", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
			{Category: "sensitive", Source: "legacy-profile", Status: "unknown", Reason: "legacy-scope"},
		},
		Selection: Selection{Applications: []string{}, DeveloperTools: []string{}, Repositories: []string{}, Files: []File{}, Settings: []string{}},
		Omissions: []Omission{},
		Integrity: Integrity{Algorithm: "sha256", Verified: true},
	}
	appIndex := map[string]int{}
	addApp := func(id, name, source, confidence string) {
		if index, exists := appIndex[id]; exists {
			if m.Inventory.Applications[index].Source == "legacy-setup-profile" {
				m.Inventory.Applications[index].Name = name
				m.Inventory.Applications[index].Source = source
				m.Inventory.Applications[index].Confidence = confidence
			}
			return
		}
		appIndex[id] = len(m.Inventory.Applications)
		m.Inventory.Applications = append(m.Inventory.Applications, Application{ID: id, Name: name, Source: source, Confidence: confidence})
	}
	for _, app := range setup.Apps {
		id := "app:" + app
		addApp(id, app, "legacy-setup-profile", "exact-id")
		m.Selection.Applications = appendUnique(m.Selection.Applications, id)
	}
	tools := make([]string, 0, len(setup.Runtimes))
	for name := range setup.Runtimes {
		tools = append(tools, name)
	}
	slices.Sort(tools)
	for _, name := range tools {
		id := "runtime:" + name
		m.Inventory.DeveloperTools = append(m.Inventory.DeveloperTools, DeveloperTool{ID: id, Name: name, Version: setup.Runtimes[name], Source: "legacy-setup-profile", Confidence: "version-detected"})
		m.Selection.DeveloperTools = append(m.Selection.DeveloperTools, id)
	}
	for _, repo := range setup.Repos {
		id := StableID("repo", repo.Remote+"\x00"+repo.Path)
		if !validRemote(repo.Remote) {
			m.Omissions = append(m.Omissions, Omission{Category: "repositories", ItemID: id, Reason: "unsupported"})
			continue
		}
		m.Inventory.Repositories = append(m.Inventory.Repositories, Repository{ID: id, Remote: repo.Remote, RelativePath: repo.Path, Branch: repo.Branch, Source: "legacy-setup-profile"})
		m.Selection.Repositories = append(m.Selection.Repositories, id)
	}
	if appPlan != nil {
		for _, choice := range appPlan.Choices {
			id, name := choice.App, choice.App
			confidence := "exact-id"
			if id == "" {
				name = choice.Label
				id = StableID("app", strings.ToLower(choice.Label))
				confidence = "observed"
			} else {
				id = "app:" + id
			}
			addApp(id, name, "legacy-app-plan", confidence)
			switch choice.Decision {
			case "install", "manual":
				m.Selection.Applications = appendUnique(m.Selection.Applications, id)
				m.Omissions = append(m.Omissions, Omission{Category: "applications", ItemID: id, Reason: "legacy-target-specific"})
			case "keep-windows", "later", "skip":
				m.Selection.Applications = slices.DeleteFunc(m.Selection.Applications, func(selected string) bool { return selected == id })
				m.Omissions = append(m.Omissions, Omission{Category: "applications", ItemID: id, Reason: "skipped-by-user"})
			}
		}
	}
	if len(setup.AI) > 0 {
		m.Omissions = append(m.Omissions, Omission{Category: "sensitive", Reason: "legacy-sensitive-content-not-included"})
	}
	if style != nil {
		m.Omissions = append(m.Omissions, Omission{Category: "settings", Reason: "legacy-target-specific"})
	}
	slices.Sort(m.Selection.Applications)
	slices.Sort(m.Selection.DeveloperTools)
	slices.Sort(m.Selection.Repositories)
	slices.SortFunc(m.Inventory.Applications, func(a, b Application) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(m.Inventory.Repositories, func(a, b Repository) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(m.Omissions, func(a, b Omission) int {
		if order := strings.Compare(a.Category, b.Category); order != 0 {
			return order
		}
		if order := strings.Compare(a.ItemID, b.ItemID); order != 0 {
			return order
		}
		return strings.Compare(a.Reason, b.Reason)
	})
	if err := Seal(&m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func appendUnique(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}
