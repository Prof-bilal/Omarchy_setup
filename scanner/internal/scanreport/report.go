package scanreport

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
)

const (
	Format   = "org.omarchysetup.scan-report"
	Version  = 1
	maxBytes = 8 << 20
)

type Report struct {
	Format    string           `json:"format"`
	Version   int              `json:"version"`
	Inventory engine.Inventory `json:"inventory"`
}

func New(inventory engine.Inventory) Report {
	inventory.Homes = nil
	inventory.Wallpaper = ""
	inventory.Notes = nil
	inventory.Diagnostics = nil
	return Report{Format: Format, Version: Version, Inventory: inventory}
}

func (r Report) Marshal() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("scan report is too large")
	}
	return data, nil
}

func Parse(reader io.Reader) (Report, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return Report{}, err
	}
	if len(data) > maxBytes {
		return Report{}, errors.New("scan report is too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var report Report
	if err := decoder.Decode(&report); err != nil {
		return Report{}, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return Report{}, errors.New("scan report has trailing data")
	}
	if err := report.Validate(); err != nil {
		return Report{}, err
	}
	return report, nil
}

func (r Report) Validate() error {
	if r.Format != Format || r.Version != Version {
		return errors.New("unsupported scan report format or version")
	}
	if err := r.Inventory.Setup.Validate(); err != nil {
		return errors.New("scan report has an invalid setup inventory")
	}
	if err := r.Inventory.Style.Validate(); err != nil {
		return errors.New("scan report has invalid appearance settings")
	}
	if len(r.Inventory.DetectedApps) > 10000 || len(r.Inventory.Coverage) > 1000 {
		return errors.New("scan report has too many inventory entries")
	}
	for _, app := range r.Inventory.DetectedApps {
		if len(app.ID) == 0 || len(app.ID) > 256 || len(app.Name) > 256 || len(app.Publisher) > 256 {
			return errors.New("scan report contains invalid application data")
		}
	}
	return nil
}

func Merge(current engine.Inventory, additional Report) (engine.Inventory, error) {
	if err := additional.Validate(); err != nil {
		return engine.Inventory{}, err
	}
	merged := current
	merged.DetectedApps = slices.Clone(current.DetectedApps)
	merged.Setup.Apps = slices.Clone(current.Setup.Apps)
	merged.Setup.Runtimes = maps.Clone(current.Setup.Runtimes)
	merged.Setup.Repos = slices.Clone(current.Setup.Repos)
	merged.Coverage = slices.Clone(current.Coverage)
	appIDs := map[string]bool{}
	for _, app := range merged.DetectedApps {
		appIDs[app.ID] = true
	}
	for _, app := range additional.Inventory.DetectedApps {
		if !appIDs[app.ID] {
			merged.DetectedApps = append(merged.DetectedApps, app)
			appIDs[app.ID] = true
		}
	}
	for _, id := range additional.Inventory.Setup.Apps {
		if !contains(merged.Setup.Apps, id) {
			merged.Setup.Apps = append(merged.Setup.Apps, id)
		}
	}
	for name, version := range additional.Inventory.Setup.Runtimes {
		if _, exists := merged.Setup.Runtimes[name]; !exists {
			merged.Setup.Runtimes[name] = version
		}
	}
	paths := map[string]bool{}
	for _, repo := range merged.Setup.Repos {
		paths[repo.Path] = true
	}
	for _, repo := range additional.Inventory.Setup.Repos {
		duplicate := false
		for _, existing := range merged.Setup.Repos {
			if repo.Remote == existing.Remote && repo.Path == existing.Path {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if paths[repo.Path] {
			base := path.Base(repo.Path)
			suffix := "-" + additional.Inventory.Setup.Source
			if len(base)+len(suffix) > 128 {
				base = strings.TrimRight(base[:128-len(suffix)], "-.")
			}
			candidate := "Projects/" + base + suffix
			for n := 2; paths[candidate]; n++ {
				candidate = "Projects/" + base + suffix + "-" + strconv.Itoa(n)
			}
			repo.Path = candidate
		}
		merged.Setup.Repos = append(merged.Setup.Repos, repo)
		paths[repo.Path] = true
	}
	merged.Coverage = append(merged.Coverage, additional.Inventory.Coverage...)
	if err := merged.Setup.Validate(); err != nil {
		return engine.Inventory{}, errors.New("combined scan inventory is invalid")
	}
	return merged, nil
}

func contains(items []string, wanted string) bool {
	for _, item := range items {
		if item == wanted {
			return true
		}
	}
	return false
}
