package windows

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

// PreflightStatus classifies a dual-boot readiness check outcome.
type PreflightStatus string

const (
	StatusPass        PreflightStatus = "pass"
	StatusWarning     PreflightStatus = "warning"
	StatusBlocker     PreflightStatus = "blocker"
	StatusUnavailable PreflightStatus = "unavailable"
)

// PreflightCheck describes a single non-destructive Windows dual-boot readiness probe.
type PreflightCheck struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Status      PreflightStatus `json:"status"`
	Summary     string          `json:"summary"`
	Remediation string          `json:"remediation,omitempty"`
}

// PreflightReport aggregates all dual-boot readiness checks.
type PreflightReport struct {
	Checks []PreflightCheck `json:"checks"`
}

// HasBlockers reports whether any check returned StatusBlocker.
func (r PreflightReport) HasBlockers() bool {
	for _, c := range r.Checks {
		if c.Status == StatusBlocker {
			return true
		}
	}
	return false
}

// RunPreflight executes non-destructive Windows dual-boot readiness checks.
func RunPreflight(ctx context.Context, commands execx.Runner) PreflightReport {
	return PreflightReport{
		Checks: []PreflightCheck{
			checkBitLocker(ctx, commands),
			checkFastStartup(ctx, commands),
			checkUEFIAndGPT(ctx, commands),
			checkSecureBoot(ctx, commands),
			checkESPSize(ctx, commands),
			checkShrinkableSpace(ctx, commands),
			checkStorageController(ctx, commands),
			checkGPUReadiness(ctx, commands),
			checkWiFiChipset(ctx, commands),
		},
	}
}

func checkBitLocker(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "(Get-BitLockerVolume -MountPoint $env:SystemDrive).ProtectionStatus")
	if err != nil {
		return PreflightCheck{ID: "bitlocker", Title: "BitLocker Status", Status: StatusUnavailable, Summary: "Could not query BitLocker status"}
	}
	lower := strings.ToLower(strings.TrimSpace(out))
	switch lower {
	case "on", "1":
		return PreflightCheck{
			ID:          "bitlocker",
			Title:       "BitLocker Status",
			Status:      StatusWarning,
			Summary:     "BitLocker protection is enabled on the system drive",
			Remediation: "Back up your recovery key (manage-bde -protectors -get C:) and suspend BitLocker (Suspend-BitLocker -MountPoint C: -RebootCount 0) before shrinking partitions",
		}
	case "off", "0":
		return PreflightCheck{ID: "bitlocker", Title: "BitLocker Status", Status: StatusPass, Summary: "BitLocker protection is off"}
	default:
		return PreflightCheck{ID: "bitlocker", Title: "BitLocker Status", Status: StatusUnavailable, Summary: "BitLocker protection status was not reported"}
	}
}

func checkFastStartup(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "(Get-ItemProperty -Path 'HKLM:\\SYSTEM\\CurrentControlSet\\Control\\Session Manager\\Power' -Name HiberbootEnabled -ErrorAction SilentlyContinue).HiberbootEnabled")
	if err != nil {
		return PreflightCheck{ID: "fast_startup", Title: "Windows Fast Startup", Status: StatusUnavailable, Summary: "Could not query HiberbootEnabled"}
	}
	switch strings.TrimSpace(out) {
	case "1":
		return PreflightCheck{
			ID:          "fast_startup",
			Title:       "Windows Fast Startup",
			Status:      StatusWarning,
			Summary:     "Fast Startup (hiberboot) is enabled and can leave NTFS/ESP dirty across dual-boot",
			Remediation: "Disable Fast Startup by running 'powercfg /h off' in an elevated terminal",
		}
	case "0":
		return PreflightCheck{ID: "fast_startup", Title: "Windows Fast Startup", Status: StatusPass, Summary: "Fast Startup is disabled"}
	default:
		return PreflightCheck{ID: "fast_startup", Title: "Windows Fast Startup", Status: StatusUnavailable, Summary: "HiberbootEnabled was missing or unrecognized"}
	}
}

func checkUEFIAndGPT(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "(@{fw=$env:firmware_type;ps=(Get-Disk | Where-Object IsBoot | Select-Object -First 1 -ExpandProperty PartitionStyle)} | ConvertTo-Json -Compress)")
	if err != nil {
		return PreflightCheck{ID: "uefi_gpt", Title: "UEFI & GPT Layout", Status: StatusUnavailable, Summary: "Could not query firmware or boot disk partition style"}
	}
	var payload struct {
		FW string `json:"fw"`
		PS string `json:"ps"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return PreflightCheck{ID: "uefi_gpt", Title: "UEFI & GPT Layout", Status: StatusUnavailable, Summary: "Malformed firmware/partition JSON"}
	}
	if strings.TrimSpace(payload.FW) == "" || strings.TrimSpace(payload.PS) == "" {
		return PreflightCheck{ID: "uefi_gpt", Title: "UEFI & GPT Layout", Status: StatusUnavailable, Summary: "Firmware mode or boot disk partition style was not reported"}
	}
	if !strings.EqualFold(payload.FW, "UEFI") || !strings.EqualFold(payload.PS, "GPT") {
		return PreflightCheck{
			ID:          "uefi_gpt",
			Title:       "UEFI & GPT Layout",
			Status:      StatusBlocker,
			Summary:     "System is not booted in UEFI mode with a GPT boot disk (" + payload.FW + "/" + payload.PS + ")",
			Remediation: "Convert the boot disk using 'mbr2gpt /validate /allowFullOS' and switch firmware to UEFI before installing Omarchy",
		}
	}
	return PreflightCheck{ID: "uefi_gpt", Title: "UEFI & GPT Layout", Status: StatusPass, Summary: "UEFI firmware with GPT partition style"}
}

func checkSecureBoot(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "Confirm-SecureBootUEFI")
	if err != nil {
		return PreflightCheck{ID: "secure_boot", Title: "Secure Boot", Status: StatusUnavailable, Summary: "Could not query Secure Boot state"}
	}
	switch strings.ToLower(strings.TrimSpace(out)) {
	case "true":
		return PreflightCheck{
			ID:          "secure_boot",
			Title:       "Secure Boot",
			Status:      StatusBlocker,
			Summary:     "Secure Boot is enabled; Omarchy Limine and custom ISO are not Microsoft-signed out of the box",
			Remediation: "Disable Secure Boot in UEFI firmware before booting the Omarchy ISO (re-enable only if enrolling keys with sbctl post-install)",
		}
	case "false":
		return PreflightCheck{ID: "secure_boot", Title: "Secure Boot", Status: StatusPass, Summary: "Secure Boot is disabled"}
	default:
		return PreflightCheck{ID: "secure_boot", Title: "Secure Boot", Status: StatusUnavailable, Summary: "Secure Boot state was not reported"}
	}
}

func checkESPSize(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "(Get-Partition | Where-Object { $_.GptType -eq '{c12a7328-f81f-11d2-ba4b-00a0c93ec93b}' } | Select-Object -First 1).Size")
	if err != nil {
		return PreflightCheck{ID: "esp_size", Title: "EFI System Partition Size", Status: StatusUnavailable, Summary: "Could not query EFI System Partition size"}
	}
	sizeBytes, parseErr := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if parseErr != nil || sizeBytes <= 0 {
		return PreflightCheck{ID: "esp_size", Title: "EFI System Partition Size", Status: StatusUnavailable, Summary: "No GPT EFI System Partition detected"}
	}
	const minRecommendedESP = 300 * 1024 * 1024 // 300 MiB
	if sizeBytes < minRecommendedESP {
		mib := sizeBytes / (1024 * 1024)
		return PreflightCheck{
			ID:          "esp_size",
			Title:       "EFI System Partition Size",
			Status:      StatusWarning,
			Summary:     "Windows ESP is " + strconv.FormatInt(mib, 10) + " MiB (< 300 MiB), which can fill up with Linux kernels and Btrfs snapshot entries",
			Remediation: "Install Omarchy on a second physical drive with its own 1-2 GiB ESP, or create a separate >= 512 MiB Linux ESP",
		}
	}
	return PreflightCheck{ID: "esp_size", Title: "EFI System Partition Size", Status: StatusPass, Summary: "EFI System Partition is >= 300 MiB"}
}

func checkShrinkableSpace(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "$p=Get-Partition -DriveLetter $env:SystemDrive.TrimEnd(':'); $s=Get-PartitionSupportedSize -DriveLetter $env:SystemDrive.TrimEnd(':'); (@{free=($p.Size - $s.SizeMin)} | ConvertTo-Json -Compress)")
	if err != nil {
		return PreflightCheck{ID: "shrinkable_space", Title: "Shrinkable NTFS Space", Status: StatusUnavailable, Summary: "Could not query Get-PartitionSupportedSize"}
	}
	var payload struct {
		Free *int64 `json:"free"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || payload.Free == nil || *payload.Free < 0 {
		return PreflightCheck{ID: "shrinkable_space", Title: "Shrinkable NTFS Space", Status: StatusUnavailable, Summary: "Malformed partition size JSON"}
	}
	const minRecommendedFree = 40 * 1024 * 1024 * 1024 // 40 GiB
	if *payload.Free < minRecommendedFree {
		gib := *payload.Free / (1024 * 1024 * 1024)
		return PreflightCheck{
			ID:          "shrinkable_space",
			Title:       "Shrinkable NTFS Space",
			Status:      StatusWarning,
			Summary:     "Only " + strconv.FormatInt(gib, 10) + " GiB can be shrunk from the Windows partition (< 40 GiB recommended)",
			Remediation: "Free disk space or install Omarchy on a dedicated secondary drive",
		}
	}
	return PreflightCheck{ID: "shrinkable_space", Title: "Shrinkable NTFS Space", Status: StatusPass, Summary: "At least 40 GiB of shrinkable space is available"}
}

func checkStorageController(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "(@{pnp=@(Get-PnpDevice -PresentOnly -Class SCSIAdapter,HDC,System | Select-Object -ExpandProperty FriendlyName); drv=@(Get-CimInstance Win32_PnPSignedDriver | Where-Object { $_.DriverName -match 'iaStorVD|iaStorAC|iaStorF|rcraid' } | Select-Object -ExpandProperty DriverName)} | ConvertTo-Json -Compress)")
	var controller struct {
		PNP    []string `json:"pnp"`
		Driver []string `json:"drv"`
	}
	if err != nil || json.Unmarshal([]byte(out), &controller) != nil || len(controller.PNP)+len(controller.Driver) == 0 {
		return PreflightCheck{ID: "storage_controller", Title: "Storage Controller (AHCI vs VMD/RST)", Status: StatusUnavailable, Summary: "Could not query storage controller drivers"}
	}
	lower := strings.ToLower(strings.Join(append(controller.PNP, controller.Driver...), " "))
	if strings.Contains(lower, "iastorvd") || strings.Contains(lower, "iastorac") || strings.Contains(lower, "iastorf") || strings.Contains(lower, "rcraid") || strings.Contains(lower, "vmd") || strings.Contains(lower, "raid") {
		return PreflightCheck{
			ID:          "storage_controller",
			Title:       "Storage Controller (AHCI vs VMD/RST)",
			Status:      StatusBlocker,
			Summary:     "Intel VMD/RST or RAID storage controller detected; Linux installer may not see NVMe drives",
			Remediation: "Switch storage controller from VMD/RAID to AHCI in BIOS/UEFI (use Windows Safe Boot so Windows loads the AHCI driver without BSOD)",
		}
	}
	return PreflightCheck{ID: "storage_controller", Title: "Storage Controller (AHCI vs VMD/RST)", Status: StatusPass, Summary: "AHCI/NVMe storage controller without VMD/RST"}
}

var pciVendorPattern = regexp.MustCompile(`(?i)\bPCI\\VEN_([0-9a-f]{4})&DEV_[0-9a-f]{4}\b`)

func checkGPUReadiness(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty PNPDeviceID")
	check := PreflightCheck{ID: "gpu", Title: "Graphics Readiness", Status: StatusUnavailable, Summary: "No graphics PCI IDs were reported"}
	ids := pciVendorPattern.FindAllStringSubmatch(out, -1)
	if err != nil || len(ids) == 0 {
		return check
	}
	check.Status = StatusPass
	check.Summary = "Recognized Intel or AMD graphics PCI vendor; device-specific driver support is unverified"
	for _, id := range ids {
		switch strings.ToUpper(id[1]) {
		case "8086", "1002":
		case "10DE":
			check.Status = StatusWarning
			check.Summary = "NVIDIA graphics detected; verify driver support for the model before installing"
			check.Remediation = "Test graphics output from the installer before changing the disk layout"
			return check
		default:
			check.Status = StatusWarning
			check.Summary = "Unrecognized graphics PCI vendor; Linux driver support is unverified"
		}
	}
	return check
}

func checkWiFiChipset(ctx context.Context, commands execx.Runner) PreflightCheck {
	out, err := powershell(ctx, commands, "Get-NetAdapter -Physical | Where-Object { $_.NdisPhysicalMedium -in 1,9 } | Select-Object -ExpandProperty PnPDeviceID")
	if err != nil || !pciVendorPattern.MatchString(out) {
		return PreflightCheck{ID: "wifi_chipset", Title: "Wi-Fi Chipset Readiness", Status: StatusUnavailable, Summary: "Could not query physical Wi-Fi adapter PCI IDs"}
	}
	upper := strings.ToUpper(out)
	if strings.Contains(upper, "VEN_14E4") {
		return PreflightCheck{
			ID:          "wifi_chipset",
			Title:       "Wi-Fi Chipset Readiness",
			Status:      StatusWarning,
			Summary:     "Broadcom Wi-Fi adapter (VEN_14E4) detected; may require proprietary firmware or out-of-tree driver on Linux",
			Remediation: "Keep Ethernet or USB tethering ready for first-login setup",
		}
	}
	return PreflightCheck{ID: "wifi_chipset", Title: "Wi-Fi Chipset Readiness", Status: StatusPass, Summary: "No known problematic Wi-Fi PCI vendor detected"}
}
