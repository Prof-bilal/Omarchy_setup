package macos

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func probeHardware(ctx context.Context, commands execx.Runner, snap *Snapshot) {
	snap.Arch = runtime.GOARCH
	if commands == nil {
		return
	}
	if out, err := commands.Output(ctx, "sw_vers", "-productVersion"); err == nil {
		snap.OSVersion = strings.TrimSpace(string(out))
	}
	if out, err := commands.Output(ctx, "sysctl", "-n", "hw.optional.arm64"); err == nil {
		switch strings.TrimSpace(string(out)) {
		case "1":
			snap.Arch = "arm64"
		case "0":
			snap.Arch = "amd64"
		}
	}
	if snap.Arch == "arm64" {
		snap.GPU = "apple"
		snap.Notes = append(snap.Notes, "Apple Silicon (arm64) detected: standard Omarchy x86_64 ISO cannot boot natively on Apple Silicon; export can be restored onto an x86_64 Omarchy machine or VM.")
	}

	if out, err := commands.Output(ctx, "system_profiler", "SPDisplaysDataType", "-json"); err == nil {
		var parsed struct {
			Displays []struct {
				Model string `json:"sppci_model"`
				Items []struct {
					Retina string `json:"spdisplays_retina"`
				} `json:"spdisplays_ndrvs"`
			} `json:"SPDisplaysDataType"`
		}
		if json.Unmarshal(out, &parsed) == nil {
			for _, d := range parsed.Displays {
				lower := strings.ToLower(d.Model)
				switch {
				case strings.Contains(lower, "amd") || strings.Contains(lower, "radeon"):
					snap.GPU = "amd"
				case strings.Contains(lower, "intel"):
					snap.GPU = "intel"
				case strings.Contains(lower, "nvidia"):
					snap.GPU = "nvidia"
				case strings.Contains(lower, "apple"):
					snap.GPU = "apple"
				}
				for _, item := range d.Items {
					if strings.EqualFold(item.Retina, "spdisplays_yes") {
						snap.Scale = 2
					}
				}
			}
		}
	}

	if snap.Arch == "amd64" {
		if out, err := commands.Output(ctx, "system_profiler", "SPiBridgeDataType", "-json"); err == nil {
			var bridge struct {
				Models []struct {
					Name string `json:"ibridge_model_name"`
				} `json:"SPiBridgeDataType"`
			}
			if json.Unmarshal(out, &bridge) == nil {
				for _, model := range bridge.Models {
					if strings.Contains(strings.ToLower(model.Name), "t2") {
						snap.IsAppleT2 = true
						snap.Notes = append(snap.Notes, "Apple T2 Security Chip detected: verify Linux T2 driver support and external boot policy in Startup Security Utility.")
						break
					}
				}
			}
		}
		var bootDisk struct{ FilesystemType string }
		if err := diskutilJSON(ctx, commands, &bootDisk, "info", "-plist", "/"); err == nil && strings.EqualFold(bootDisk.FilesystemType, "apfs") {
			snap.Notes = append(snap.Notes, "macOS boots from APFS; back up the Mac and use Disk Utility to check whether the container can be resized before dual-booting.")
		}
	}

	if out, err := commands.Output(ctx, "system_profiler", "SPAirPortDataType", "-json"); err == nil {
		if strings.Contains(strings.ToLower(string(out)), "broadcom") {
			snap.Notes = append(snap.Notes, "Broadcom Wi-Fi chipset detected: keep Ethernet or USB tethering ready for first-login Omarchy setup.")
		}
	}

	if out, err := commands.Output(ctx, "fdesetup", "status"); err == nil {
		if strings.Contains(strings.ToLower(string(out)), "filevault is on") {
			snap.FileVaultOn = true
			snap.Notes = append(snap.Notes, "FileVault is enabled. Export from the unlocked macOS session and keep the FileVault recovery method available.")
		}
	}
}
