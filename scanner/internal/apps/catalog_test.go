package apps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstalledMappingMatchesCatalog(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate catalog package")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../omarchy-integration/mappings/apps.json"))
	if err != nil {
		t.Fatal(err)
	}
	var mapping struct {
		Version  int               `json:"schema_version"`
		Packages map[string]string `json:"packages"`
	}
	if err := json.Unmarshal(data, &mapping); err != nil {
		t.Fatal(err)
	}
	if mapping.Version != 1 {
		t.Fatalf("mapping schema_version = %d, want 1", mapping.Version)
	}

	for id, packageName := range mapping.Packages {
		entry, ok := Lookup(id)
		if !ok {
			t.Errorf("installed mapping %q is absent from catalog", id)
			continue
		}
		matched := false
		for _, route := range entry.Routes {
			if route.Kind == "arch" && route.Package == packageName {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("installed mapping %q -> %q has no matching Arch catalog route", id, packageName)
		}
	}

	for _, entry := range Catalog() {
		for _, route := range entry.Routes {
			if route.Kind == "arch" && route.SameApp && mapping.Packages[entry.ID] != route.Package {
				t.Errorf("exact Arch route %q -> %q is missing from installed mappings", entry.ID, route.Package)
			}
		}
	}
}

func TestLinuxPackageSourcesMatchOnlyVerifiedRoutes(t *testing.T) {
	for _, app := range []Detected{
		{ID: "pacman:git", Name: "git", Publisher: "Pacman"},
		{ID: "flatpak:com.obsproject.Studio", Name: "OBS Studio", Publisher: "Flatpak"},
	} {
		if entry, ok := Match(Catalog(), app); !ok || entry.ID == "" {
			t.Errorf("verified package route not matched for %+v: %q, %v", app, entry.ID, ok)
		}
	}
	if _, ok := Match(Catalog(), Detected{ID: "pacman:unlisted-app", Name: "unlisted-app"}); ok {
		t.Fatal("unlisted package was assigned a verified app route")
	}
}
