package windows

import (
	"context"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func storageMode(ctx context.Context, commands execx.Runner) (string, error) {
	devices, err := powershell(ctx, commands, "Get-PnpDevice -PresentOnly -Class SCSIAdapter,HDC | Select-Object -ExpandProperty FriendlyName")
	if err != nil {
		return "unknown", err
	}
	lower := strings.ToLower(devices)
	switch {
	case strings.Contains(lower, "raid") || strings.Contains(lower, " rst"):
		return "RAID/RST controller detected", nil
	case strings.Contains(lower, "ahci"):
		return "AHCI controller detected", nil
	default:
		return "unknown", nil
	}
}
