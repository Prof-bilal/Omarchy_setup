//go:build linux

package scan

import "testing"

func TestStorageModeUsesStorageControllerLines(t *testing.T) {
	if got := storageMode("01:00.0 VGA compatible controller: NVIDIA Corporation RAID"); got != "unknown" {
		t.Fatalf("GPU line reported as storage: %q", got)
	}
	if got := storageMode("00:17.0 SATA controller: Intel Corporation AHCI Controller"); got != "AHCI controller detected" {
		t.Fatalf("SATA line result = %q", got)
	}
	if got := storageMode("00:17.0 SATA controller: Intel Corporation Controller"); got != "unknown" {
		t.Fatalf("generic SATA line inferred AHCI mode: %q", got)
	}
	if got := storageMode("00:0e.0 RAID bus controller: Intel Corporation Volume Management Device"); got != "RAID controller detected" {
		t.Fatalf("RAID line result = %q", got)
	}
}
