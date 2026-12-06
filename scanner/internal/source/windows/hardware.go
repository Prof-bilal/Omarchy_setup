package windows

import (
	"context"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func collectHardware(ctx context.Context, commands execx.Runner, result *engine.Inventory) {
	status, reason := "complete", "supported Windows hardware probes completed"
	secure, secureErr := powershell(ctx, commands, "Confirm-SecureBootUEFI")
	if secureErr != nil || secure == "" {
		secure, status, reason = "unknown", "partial", "Secure Boot state was unavailable; firmware may not support this query or access may be restricted"
	}
	mode, storageErr := storageMode(ctx, commands)
	if storageErr != nil {
		status, reason = "partial", "storage controller information was unavailable"
	}
	gpu, gpuErr := powershell(ctx, commands, "Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty Name")
	if gpuErr != nil {
		status, reason = "partial", "one or more hardware probes were unavailable"
	} else {
		result.Setup.Hardware.GPU = gpuVendor(gpu)
	}
	result.Notes = append(result.Notes, "Secure Boot: "+secure+" (check the custom ISO signing requirements before booting)", "Storage mode: "+mode)
	if status != "complete" {
		addDiagnostic(result, "hardware", reason)
	}
	addCoverage(result, "hardware", "windows", status, reason)
}

func gpuVendor(name string) string {
	switch lower := strings.ToLower(name); {
	case strings.Contains(lower, "nvidia"):
		return "nvidia"
	case strings.Contains(lower, "amd") || strings.Contains(lower, "radeon"):
		return "amd"
	case strings.Contains(lower, "intel"):
		return "intel"
	default:
		return "unknown"
	}
}
