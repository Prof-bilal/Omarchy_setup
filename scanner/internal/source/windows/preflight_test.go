package windows

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

type mockPSRunner struct {
	responses map[string]string
	errs      map[string]error
}

func (m mockPSRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	script := ""
	if len(args) > 0 {
		script = args[len(args)-1]
	}
	for needle, err := range m.errs {
		if strings.Contains(script, needle) {
			return nil, err
		}
	}
	for needle, resp := range m.responses {
		if strings.Contains(script, needle) {
			return []byte(resp), nil
		}
	}
	return nil, errors.New("unexpected command")
}

func (m mockPSRunner) Run(ctx context.Context, name string, args ...string) error { return nil }
func (m mockPSRunner) RunProcess(ctx context.Context, p execx.Process) error      { return nil }

func TestRunPreflightCleanSystem(t *testing.T) {
	runner := mockPSRunner{
		responses: map[string]string{
			"Get-BitLockerVolume":        "Off",
			"HiberbootEnabled":           "0",
			"firmware_type":              `{"fw":"UEFI","ps":"GPT"}`,
			"Confirm-SecureBootUEFI":     "False",
			"GptType":                    "536870912",             // 512 MiB
			"Get-PartitionSupportedSize": `{"free":107374182400}`, // 100 GiB
			"Win32_PnPSignedDriver":      `{"pnp":["Standard NVM Express Controller"],"drv":null}`,
			"Get-NetAdapter":             `PCI\VEN_8086&DEV_2725`,
			"Win32_VideoController":      `PCI\VEN_8086&DEV_46A6`,
		},
	}
	rep := RunPreflight(context.Background(), runner)
	if rep.HasBlockers() {
		t.Fatalf("expected no blockers on clean system, got %+v", rep.Checks)
	}
	for _, c := range rep.Checks {
		if c.Status != StatusPass {
			t.Fatalf("expected pass for %s, got %s (%s)", c.ID, c.Status, c.Summary)
		}
	}
}

func TestRunPreflightBlockersAndWarnings(t *testing.T) {
	runner := mockPSRunner{
		responses: map[string]string{
			"Get-BitLockerVolume":        "On",
			"HiberbootEnabled":           "1",
			"firmware_type":              `{"fw":"Legacy","ps":"MBR"}`,
			"Confirm-SecureBootUEFI":     "True",
			"GptType":                    "104857600",            // 100 MiB
			"Get-PartitionSupportedSize": `{"free":21474836480}`, // 20 GiB
			"Win32_PnPSignedDriver":      `{"pnp":["Intel VMD Controller"],"drv":["iaStorVD"]}`,
			"Get-NetAdapter":             `PCI\VEN_14E4&DEV_43A0`,
			"Win32_VideoController":      "PCI\\VEN_8086&DEV_46A6\nPCI\\VEN_10DE&DEV_28E0\n",
		},
	}
	rep := RunPreflight(context.Background(), runner)
	if !rep.HasBlockers() {
		t.Fatal("expected blockers on misconfigured system")
	}
	expected := map[string]PreflightStatus{
		"bitlocker":          StatusWarning,
		"fast_startup":       StatusWarning,
		"uefi_gpt":           StatusBlocker,
		"secure_boot":        StatusBlocker,
		"esp_size":           StatusWarning,
		"shrinkable_space":   StatusWarning,
		"storage_controller": StatusBlocker,
		"wifi_chipset":       StatusWarning,
		"gpu":                StatusWarning,
	}
	for _, c := range rep.Checks {
		if want, ok := expected[c.ID]; ok && c.Status != want {
			t.Fatalf("check %s: expected %s, got %s (%s)", c.ID, want, c.Status, c.Summary)
		}
	}
}

func TestRunPreflightDoesNotPassWhenProbesReturnNoEvidence(t *testing.T) {
	runner := mockPSRunner{responses: map[string]string{
		"Get-BitLockerVolume": "Unknown", "HiberbootEnabled": "",
		"firmware_type": `{"fw":null,"ps":"GPT"}`, "Confirm-SecureBootUEFI": "Unknown",
		"GptType": "", "Get-PartitionSupportedSize": `{"free":null}`,
		"Win32_PnPSignedDriver": `{"pnp":null,"drv":null}`,
		"Win32_VideoController": `ROOT\BASICDISPLAY`, "Get-NetAdapter": "",
	}}
	report := RunPreflight(context.Background(), runner)
	for _, check := range report.Checks {
		if check.Status != StatusUnavailable {
			t.Errorf("%s = %s, want unavailable", check.ID, check.Status)
		}
	}
}
