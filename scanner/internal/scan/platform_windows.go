package scan

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func windowsText(data []byte) string {
	if len(data) < 2 || (data[1] != 0 && binary.LittleEndian.Uint16(data) != 0xfeff) {
		return string(data)
	}
	units := make([]uint16, 0, len(data)/2)
	for len(data) >= 2 {
		units = append(units, binary.LittleEndian.Uint16(data))
		data = data[2:]
	}
	return strings.TrimPrefix(string(utf16.Decode(units)), "\ufeff")
}
func platform(ctx context.Context, commands execx.Runner, r *Result, home string) map[string]bool {
	registry := func(key, name string) string {
		for _, line := range strings.Split(output(ctx, commands, "reg", "query", key, "/v", name), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, name+" ") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				_, value, _ := strings.Cut(line, fields[1])
				return strings.TrimSpace(value)
			}
		}
		return ""
	}
	r.Wallpaper = registry(`HKCU\Control Panel\Desktop`, "WallPaper")
	if dpi, err := strconv.ParseInt(registry(`HKCU\Control Panel\Desktop`, "LogPixels"), 0, 64); err == nil && dpi >= 96 && dpi <= 384 {
		r.Setup.Hardware.Scale = float64(dpi) / 96
	}
	if registry(`HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme") == "0x1" {
		r.Style.Mode = "light"
	}
	data, _ := commands.Output(ctx, "wsl.exe", "--list", "--quiet")
	defaultDistro := output(ctx, commands, "wsl.exe", "--exec", "printenv", "WSL_DISTRO_NAME")
	local := os.Getenv("LOCALAPPDATA")
	terminals := []string{
		filepath.Join(local, "Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(local, "Packages", "Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(local, "Microsoft", "Windows Terminal", "settings.json"),
	}
	for _, name := range terminals {
		if data, err := os.ReadFile(name); err == nil && windowsTerminal(data, &r.Style) {
			break
		}
	}
	for _, distro := range strings.Split(windowsText(data), "\n") {
		distro = strings.TrimSpace(strings.Trim(distro, "\x00"))
		if distro == "" || strings.ContainsAny(distro, `/\:`) {
			continue
		}
		if strings.HasPrefix(distro, "docker-desktop") {
			continue
		}
		linuxHome := output(ctx, commands, "wsl.exe", "-d", distro, "--exec", "printenv", "HOME")
		if strings.HasPrefix(linuxHome, "/home/") && !strings.Contains(linuxHome, "..") {
			candidate := `\\wsl.localhost\` + distro + strings.ReplaceAll(linuxHome, "/", `\`)
			if _, err := os.Stat(candidate); err == nil {
				if distro == defaultDistro {
					r.Homes = append([]string{candidate}, r.Homes...)
				} else {
					r.Homes = append(r.Homes, candidate)
				}
			}
		}
	}
	root := filepath.Join(home, "scoop", "apps")
	dirs, _ := os.ReadDir(root)
	r.DetectedApps = collectWindowsApps(ctx, commands, &r.Notes)
	for _, entry := range dirs {
		if entry.IsDir() {
			r.DetectedApps = append(r.DetectedApps, apps.Detected{ID: "scoop:" + entry.Name(), Name: entry.Name()})
		}
	}
	secure := output(ctx, commands, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Confirm-SecureBootUEFI")
	if secure == "" {
		secure = "unknown"
	}
	storage := strings.ToLower(output(ctx, commands, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"Get-PnpDevice -PresentOnly -Class SCSIAdapter,HDC | Select-Object -ExpandProperty FriendlyName"))
	mode := "unknown"
	if strings.Contains(storage, "raid") || strings.Contains(storage, " rst") {
		mode = "RAID/RST controller detected"
	} else if strings.Contains(storage, "ahci") {
		mode = "AHCI controller detected"
	}
	gpu := strings.ToLower(output(ctx, commands, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty Name"))
	switch {
	case strings.Contains(gpu, "nvidia"):
		r.Setup.Hardware.GPU = "nvidia"
	case strings.Contains(gpu, "amd") || strings.Contains(gpu, "radeon"):
		r.Setup.Hardware.GPU = "amd"
	case strings.Contains(gpu, "intel"):
		r.Setup.Hardware.GPU = "intel"
	}
	r.Notes = append(r.Notes, "Secure Boot: "+secure+" (check the custom ISO signing requirements before booting)", "Storage mode: "+mode)
	return nil
}

func collectWindowsApps(parent context.Context, commands execx.Runner, notes *[]string) []apps.Detected {
	// Read locally registered apps without updating package sources or requiring elevation.
	const inventory = `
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
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	data, err := commands.Output(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", inventory)
	var result struct {
		Records []apps.Detected
		Partial bool
	}
	if err != nil || json.Unmarshal([]byte(windowsText(data)), &result) != nil {
		*notes = append(*notes, "Windows app inventory could not be read. Review installed apps manually before switching.")
		return nil
	}
	if result.Partial {
		*notes = append(*notes, "Microsoft Store app inventory was unavailable. Review Store apps manually.")
	}
	return result.Records
}
