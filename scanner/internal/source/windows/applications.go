package windows

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

const windowsApplicationInventory = `
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$records = @()
$paths = @(
  'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'
)
foreach ($item in (Get-ItemProperty -Path $paths -ErrorAction SilentlyContinue)) {
  if (!$item.DisplayName -or $item.SystemComponent -eq 1 -or $item.ParentKeyName -or $item.ReleaseType -in @('Update','Hotfix','Security Update','Driver')) { continue }
  $id = ''
  if ($item.WinGetPackageIdentifier) { $id = 'winget:' + $item.WinGetPackageIdentifier }
  $records += @{ ID = $id; Name = [string]$item.DisplayName; Publisher = [string]$item.Publisher }
}
$partial = $false
try {
  foreach ($app in (Get-AppxPackage -PackageTypeFilter Main -ErrorAction Stop)) {
    if ($app.IsFramework -or $app.NonRemovable -or $app.IsResourcePackage) { continue }
    $records += @{ ID = 'store:' + $app.Name; Name = $app.Name; Publisher = '' }
  }
} catch { $partial = $true }
@{ records = $records; partial = $partial } | ConvertTo-Json -Depth 4 -Compress
`

func ParseWindowsApplications(data []byte) ([]apps.Detected, bool, error) {
	var result struct {
		Records []apps.Detected `json:"records"`
		Partial bool            `json:"partial"`
	}
	if err := json.Unmarshal([]byte(windowsText(data)), &result); err != nil {
		return nil, false, err
	}
	if result.Records == nil {
		return nil, result.Partial, errors.New("Windows application output has no records array")
	}
	return deduplicate(result.Records), result.Partial, nil
}

func deduplicate(records []apps.Detected) []apps.Detected {
	seen := map[string]bool{}
	result := make([]apps.Detected, 0, len(records))
	for _, record := range records {
		key := strings.ToLower(strings.TrimSpace(record.ID) + "\x00" + strings.TrimSpace(record.Name) + "\x00" + strings.TrimSpace(record.Publisher))
		if key == "\x00\x00" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, record)
	}
	slices.SortFunc(result, func(a, b apps.Detected) int {
		if order := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); order != 0 {
			return order
		}
		if order := strings.Compare(strings.ToLower(a.ID), strings.ToLower(b.ID)); order != 0 {
			return order
		}
		return cmp.Compare(strings.ToLower(a.Publisher), strings.ToLower(b.Publisher))
	})
	return result
}

func collectApplications(ctx context.Context, commands execx.Runner, result *engine.Inventory, home string, installed map[string]bool) {
	text, err := powershell(ctx, commands, windowsApplicationInventory)
	var found []apps.Detected
	status, reason := "partial", "Windows registry, current-user Store and Scoop are supported sources; other app sources may be omitted"
	if err != nil {
		status, reason = "partial", "Windows registry and Store app inventory was unavailable"
		addDiagnostic(result, "applications", reason)
	} else {
		var storePartial bool
		found, storePartial, err = ParseWindowsApplications([]byte(text))
		if err != nil {
			status, reason = "partial", "Windows application output could not be parsed"
			addDiagnostic(result, "applications", reason)
		} else if storePartial {
			status, reason = "partial", "Microsoft Store app inventory was unavailable"
			addDiagnostic(result, "applications", reason)
		}
	}
	root := filepath.Join(home, "scoop", "apps")
	dirs, scoopErr := os.ReadDir(root)
	if scoopErr == nil {
		for _, entry := range dirs {
			if entry.IsDir() {
				found = append(found, apps.Detected{ID: "scoop:" + entry.Name(), Name: entry.Name()})
			}
		}
	}
	if err != nil && scoopErr != nil {
		status, reason = "unavailable", "Windows app inventory and Scoop directory were unavailable"
	}
	result.DetectedApps = deduplicate(append(result.DetectedApps, found...))
	for key, value := range normalizedInstalled(result.DetectedApps) {
		installed[key] = value
	}
	addCatalogMatches(result.DetectedApps, installed)
	addCoverage(result, "applications", "windows", status, reason)
}
