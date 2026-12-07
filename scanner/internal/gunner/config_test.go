package gunner

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/linux"
)

func TestGenerateAndWriteSingleBootConfig(t *testing.T) {
	snap := linux.OmarchySnapshot{
		Hostname: "my-omarchy",
		Locale:   "en_US.UTF-8",
		Keymap:   "us",
		Timezone: "America/New_York",
	}
	const diskSize = 128<<30 + 4096
	cfg, err := GenerateSingleBootConfig(snap, "/dev/disk/by-id/nvme-Samsung_SSD_990", diskSize)
	if err != nil {
		t.Fatalf("GenerateSingleBootConfig failed: %v", err)
	}
	outDir := t.TempDir()
	if err := WriteUserConfiguration(outDir, cfg); err != nil {
		t.Fatalf("WriteUserConfiguration failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(outDir, ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	var written struct {
		Bootloader struct{ Bootloader string } `json:"bootloader_config"`
		Disk       struct {
			Devices []struct {
				Device     string
				Wipe       bool
				Partitions []struct {
					FS         string `json:"fs_type"`
					ID         string `json:"obj_id"`
					Start      struct{ Value int64 }
					Size       struct{ Value int64 }
					Subvolumes []struct{ Name, Mountpoint string } `json:"btrfs"`
				}
			} `json:"device_modifications"`
			Encryption struct {
				Type       string `json:"encryption_type"`
				Partitions []string
			} `json:"disk_encryption"`
		} `json:"disk_config"`
	}
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatal(err)
	}
	if len(written.Disk.Devices) != 1 || len(written.Disk.Devices[0].Partitions) != 2 {
		t.Fatalf("unexpected disk layout: %+v", written.Disk)
	}
	device := written.Disk.Devices[0]
	esp, root := device.Partitions[0], device.Partitions[1]
	enc := written.Disk.Encryption
	if !device.Wipe || device.Device != cfg.TargetDisk || written.Bootloader.Bootloader != "Limine" ||
		enc.Type != "luks" || len(enc.Partitions) != 1 || enc.Partitions[0] != root.ID ||
		esp.FS != "fat32" || root.FS != "btrfs" || esp.Start.Value+esp.Size.Value != root.Start.Value ||
		root.Start.Value+root.Size.Value != (128<<30)-(1<<20) ||
		len(root.Subvolumes) == 0 || root.Subvolumes[0].Name != "@" || root.Subvolumes[0].Mountpoint != "/" {
		t.Fatalf("unexpected Gunner config: %s", data)
	}
	if err := WriteUserConfiguration(outDir, cfg); err == nil {
		t.Fatal("existing Gunner configuration was overwritten")
	}
	if _, err := GenerateSingleBootConfig(snap, "/dev/nvme0n1", diskSize); err == nil {
		t.Fatal("expected relative disk path to be rejected")
	}
	if _, err := GenerateSingleBootConfig(snap, cfg.TargetDisk, 1<<30); err == nil {
		t.Fatal("expected undersized disk to be rejected")
	}
}

func TestValidateStagingTargetBlocksSameDiskAndAllowsExternal(t *testing.T) {
	disks := []linux.DiskDevice{
		{
			Name: "nvme0n1",
			Path: "/dev/nvme0n1",
			Type: "disk",
			Children: []linux.DiskDevice{
				{Name: "nvme0n1p2", Type: "part", PKName: "nvme0n1", MountPoint: "/"},
			},
		},
		{
			Name: "sda",
			Path: "/dev/sda",
			Type: "disk",
			Children: []linux.DiskDevice{
				{Name: "sda1", Type: "part", PKName: "sda", MountPoint: "/mnt/cidata"},
			},
		},
	}

	if err := ValidateStagingTarget("/dev/nvme0n1", "/home/user/export", disks); !errors.Is(err, ErrStagingSameDisk) {
		t.Fatalf("expected ErrStagingSameDisk, got %v", err)
	}
	if err := ValidateStagingTarget("/dev/nvme0n1", "/mnt/cidata/out", disks); err != nil {
		t.Fatalf("expected external USB /mnt/cidata to be allowed, got %v", err)
	}
	disks[0].Children[0].MountPoint = ""
	disks[0].Children[0].Children = []linux.DiskDevice{
		{Name: "cryptroot", Type: "crypt", PKName: "nvme0n1p2", MountPoint: "/"},
	}
	if err := ValidateStagingTarget("/dev/nvme0n1", "/home/user/export", disks); !errors.Is(err, ErrStagingSameDisk) {
		t.Fatalf("expected encrypted root to map to its physical disk, got %v", err)
	}
	if err := ValidateStagingTarget("/dev/unknown", "/mnt/cidata/out", disks); !errors.Is(err, ErrStagingUnknown) {
		t.Fatalf("expected unknown target to fail closed, got %v", err)
	}
}

func TestCheckStagingCapacity(t *testing.T) {
	if err := CheckStagingCapacity(1000, 1100, "ext4", 500); !errors.Is(err, ErrInsufficientSpace) {
		t.Fatalf("expected ErrInsufficientSpace for <1.2x headroom, got %v", err)
	}
	if err := CheckStagingDF([]byte("Avail Type\n1200 vfat\n"), 1000, 4<<30); !errors.Is(err, ErrFAT32FileTooLarge) {
		t.Fatalf("expected ErrFAT32FileTooLarge, got %v", err)
	}
	if err := CheckStagingDF([]byte("unparseable"), 1000, 100); err == nil {
		t.Fatal("unreadable capacity output was accepted")
	}
	if err := CheckStagingCapacity(1000, 1500, "exfat", (5 << 30)); err != nil {
		t.Fatalf("expected exfat 1.5x headroom to pass, got %v", err)
	}
}
