// Package gunner generates single-boot Gunner unattended-install configurations and validates staging safety.
package gunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/linux"
)

const (
	ConfigFile      = "user_configuration.json"
	fat32MaxFileLen = (int64(4) << 30) - 1
)

var (
	ErrStagingSameDisk   = errors.New("staging output directory resides on the target wipe disk")
	ErrStagingUnknown    = errors.New("could not verify that staging and target are on separate physical disks")
	ErrInsufficientSpace = errors.New("staging drive lacks required 1.2x free space headroom")
	ErrFAT32FileTooLarge = errors.New("file exceeds 4 GiB FAT32 single-file limit")
)

// UserConfiguration models the single-boot Gunner installer configuration.
type UserConfiguration struct {
	Hostname   string         `json:"hostname"`
	Timezone   string         `json:"timezone"`
	TargetDisk string         `json:"-"`
	Locale     map[string]any `json:"locale_config"`
	Bootloader map[string]any `json:"bootloader_config"`
	Disk       map[string]any `json:"disk_config"`
	Install    map[string]any `json:"omarchy_install"`
}

// GenerateSingleBootConfig builds a single-boot Btrfs+LUKS2+Limine Gunner configuration.
func GenerateSingleBootConfig(snap linux.OmarchySnapshot, targetDisk string, diskBytes int64) (UserConfiguration, error) {
	disk := strings.TrimSpace(targetDisk)
	if !stableDiskPath(disk) {
		return UserConfiguration{}, errors.New("single-boot requires a stable /dev/disk/by-id/... whole-disk path")
	}
	const mib int64 = 1 << 20
	const espSize int64 = 2 << 30
	const rootID = "8c2c2b92-1070-455d-b76a-56263bab24aa"
	rootStart := mib + espSize
	rootSize := (diskBytes / mib * mib) - rootStart - mib
	if rootSize <= 0 {
		return UserConfiguration{}, errors.New("target disk has insufficient space for the Gunner partition layout")
	}
	size := func(bytes int64) map[string]any {
		return map[string]any{"unit": "B", "value": bytes, "sector_size": map[string]any{"unit": "B", "value": 512}}
	}
	hostname := strings.TrimSpace(snap.Hostname)
	if hostname == "" {
		hostname = "omarchy"
	}
	locale := strings.TrimSpace(snap.Locale)
	if locale == "" {
		locale = "en_US.UTF-8"
	}
	keymap := strings.TrimSpace(snap.Keymap)
	if keymap == "" {
		keymap = "us"
	}
	tz := strings.TrimSpace(snap.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	return UserConfiguration{
		Hostname:   hostname,
		Locale:     map[string]any{"kb_layout": keymap, "sys_enc": "UTF-8", "sys_lang": locale},
		Timezone:   tz,
		TargetDisk: disk,
		Bootloader: map[string]any{"bootloader": "Limine", "uki": false, "removable": false},
		Install: map[string]any{
			"mode": "full_disk", "target_mount": "/mnt", "defer_provisioning": false,
			"boot": map[string]any{"esp_mount": "/boot", "esp_path": "/EFI/limine", "efi_binary": "limine_x64.efi", "enable_fallback": true},
		},
		Disk: map[string]any{
			"config_type": "default_layout",
			"device_modifications": []map[string]any{{
				"device": disk, "wipe": true,
				"partitions": []map[string]any{
					{"status": "create", "type": "primary", "fs_type": "fat32", "mountpoint": "/boot",
						"flags": []string{"boot", "esp"}, "mount_options": []string{}, "btrfs": []string{},
						"obj_id": "ea21d3f2-82bb-49cc-ab5d-6f81ae94e18d", "start": size(mib), "size": size(espSize)},
					{"status": "create", "type": "primary", "fs_type": "btrfs", "mountpoint": nil,
						"flags": []string{}, "mount_options": []string{"noatime", "compress=zstd:1"},
						"obj_id": rootID, "start": size(rootStart), "size": size(rootSize),
						"btrfs": []map[string]string{{"mountpoint": "/", "name": "@"}, {"mountpoint": "/home", "name": "@home"},
							{"mountpoint": "/var/log", "name": "@log"}, {"mountpoint": "/var/cache/pacman/pkg", "name": "@pkg"}}},
				},
			}},
			"disk_encryption": map[string]any{"encryption_type": "luks", "iter_time": 2000,
				"partitions": []string{rootID}, "lvm_volumes": []string{}},
		},
	}, nil
}

func stableDiskPath(disk string) bool {
	return strings.HasPrefix(disk, "/dev/disk/by-id/") && filepath.Dir(disk) == "/dev/disk/by-id" &&
		filepath.Clean(disk) == disk && !strings.ContainsAny(disk, " \t\r\n\x00")
}

// VerifyInstallDisks rechecks CIDATA and the configured wipe target in the live installer.
func VerifyInstallDisks(ctx context.Context, commands execx.Runner, cidata, target string) error {
	if !stableDiskPath(target) {
		return errors.New("single-boot requires a stable whole-disk target")
	}
	source, err := commands.Output(ctx, "findmnt", "-nrv", "-o", "SOURCE", "--mountpoint", cidata)
	if err != nil {
		return fmt.Errorf("%w: cannot identify mounted CIDATA device", ErrStagingUnknown)
	}
	cidataDevice := strings.TrimSpace(string(source))
	if !strings.HasPrefix(cidataDevice, "/dev/") || strings.ContainsAny(cidataDevice, " \t\r\n") {
		return ErrStagingUnknown
	}
	disk, err := commands.Output(ctx, "lsblk", "-dnrpo", "PATH,TYPE", "--", target)
	if err != nil {
		return ErrStagingUnknown
	}
	fields := strings.Fields(string(disk))
	if len(fields) != 2 || fields[1] != "disk" || !strings.HasPrefix(fields[0], "/dev/") {
		return ErrStagingUnknown
	}
	parents, err := commands.Output(ctx, "lsblk", "-snrpo", "PATH,TYPE", "--", cidataDevice)
	if err != nil {
		return ErrStagingUnknown
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(parents)), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || !strings.HasPrefix(f[0], "/dev/") {
			return ErrStagingUnknown
		}
		if f[1] == "disk" {
			if f[0] == fields[0] {
				return ErrStagingSameDisk
			}
			seen[f[0]] = true
		}
	}
	if len(seen) != 1 {
		return ErrStagingUnknown
	}
	return nil
}

// ValidateStagingTarget rejects exporting to a directory backed by the same physical disk as targetDisk.
func ValidateStagingTarget(targetDisk, stagingPath string, disks []linux.DiskDevice) error {
	targetDisk = strings.TrimSpace(targetDisk)
	if targetDisk == "" || stagingPath == "" || len(disks) == 0 {
		return ErrStagingUnknown
	}
	cleanStage := filepath.Clean(stagingPath)
	targetBase := filepath.Base(targetDisk)
	targetKnown := false

	var bestMount string
	stagingDisks := map[string]bool{}
	var walk func(parent string, devs []linux.DiskDevice)
	walk = func(parent string, devs []linux.DiskDevice) {
		for _, d := range devs {
			diskName := parent
			if d.Type == "disk" {
				diskName = d.Name
				if targetDisk == d.Path || targetDisk == "/dev/"+d.Name {
					targetKnown = true
					targetBase = d.Name
				}
			}
			if d.MountPoint != "" {
				mp := filepath.Clean(d.MountPoint)
				if cleanStage == mp || strings.HasPrefix(cleanStage, mp+string(filepath.Separator)) || mp == "/" {
					if len(mp) > len(bestMount) {
						bestMount = mp
						clear(stagingDisks)
					}
					if mp == bestMount {
						stagingDisks[diskName] = true
					}
				}
			}
			if len(d.Children) > 0 {
				walk(diskName, d.Children)
			}
		}
	}
	walk("", disks)

	if stagingDisks[targetBase] {
		return fmt.Errorf("%w: %s", ErrStagingSameDisk, targetDisk)
	}
	if !targetKnown || len(stagingDisks) != 1 || stagingDisks[""] {
		return ErrStagingUnknown
	}
	return nil
}

// CheckStagingCapacity enforces 1.2x free-space headroom and FAT32 4 GiB limits.
func CheckStagingCapacity(requiredBytes, freeBytes int64, fsType string, maxFileBytes int64) error {
	if requiredBytes > 0 {
		needed := requiredBytes + requiredBytes/5 // 1.2x headroom
		if freeBytes < needed {
			return fmt.Errorf("%w: need %d bytes (1.2x), have %d bytes", ErrInsufficientSpace, needed, freeBytes)
		}
	}
	if (strings.EqualFold(fsType, "vfat") || strings.EqualFold(fsType, "msdos")) && maxFileBytes > fat32MaxFileLen {
		return fmt.Errorf("%w: %d bytes", ErrFAT32FileTooLarge, maxFileBytes)
	}
	return nil
}

// CheckStagingDF checks the byte count and filesystem from GNU df's requested columns.
func CheckStagingDF(data []byte, requiredBytes, maxFileBytes int64) error {
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		return errors.New("cannot verify staging filesystem capacity")
	}
	fields := strings.Fields(lines[1])
	if len(fields) != 2 {
		return errors.New("cannot verify staging filesystem capacity")
	}
	free, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || free < 0 {
		return errors.New("cannot verify staging filesystem capacity")
	}
	return CheckStagingCapacity(requiredBytes, free, fields[1], maxFileBytes)
}

// WriteUserConfiguration atomically writes user_configuration.json into outDir.
func WriteUserConfiguration(outDir string, cfg UserConfiguration) error {
	dest := filepath.Join(outDir, ConfigFile)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("Gunner configuration already exists or is inaccessible")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(outDir, ".user_configuration-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, dest)
}
