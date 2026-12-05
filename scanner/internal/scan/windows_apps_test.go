package scan

import (
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
)

func TestWinGetInventoryUsesOnlyKnownPackageSource(t *testing.T) {
	export := `{"Sources":[
 {"SourceDetails":{"Name":"winget"},"Packages":[{"PackageIdentifier":"OBSProject.OBSStudio"},{"PackageIdentifier":"An.UnknownApp"}]},
 {"SourceDetails":{"Name":"corporate"},"Packages":[{"PackageIdentifier":"Microsoft.Excel"}]}]}`
	items, err := ParseWinGet(strings.NewReader("\ufeff" + export))
	if err != nil || len(items) != 2 {
		t.Fatalf("%+v: %v", items, err)
	}
	if entry, ok := apps.Match(apps.Catalog(), items[0]); !ok || entry.ID != "obs" {
		t.Fatalf("OBS identity did not resolve: %+v", entry)
	}
	if _, ok := apps.Match(apps.Catalog(), items[1]); ok {
		t.Fatal("unknown app matched a catalog entry")
	}
}
