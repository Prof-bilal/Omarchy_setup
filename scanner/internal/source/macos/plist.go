package macos

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func diskutilJSON(ctx context.Context, commands execx.Runner, value any, args ...string) error {
	raw, err := commands.Output(ctx, "diskutil", args...)
	if err != nil {
		return err
	}
	var decoded bytes.Buffer
	if err := commands.RunProcess(ctx, execx.Process{
		Name: "plutil", Args: []string{"-convert", "json", "-o", "-", "-"},
		Stdin: bytes.NewReader(raw), Stdout: &decoded, Timeout: 30 * time.Second,
	}); err != nil {
		return err
	}
	return json.Unmarshal(decoded.Bytes(), value)
}

var diskIdentifier = regexp.MustCompile(`^disk[0-9]+(s[0-9]+)*$`)

// CIDATAVolumes finds mounted, writable CIDATA volumes by label and device identity.
func CIDATAVolumes(ctx context.Context, commands execx.Runner) []string {
	type disk struct {
		DeviceIdentifier string
		VolumeName       string
		Partitions       []disk
		APFSVolumes      []disk
	}
	var listing struct{ AllDisksAndPartitions []disk }
	var targets []string
	if err := diskutilJSON(ctx, commands, &listing, "list", "-plist"); err == nil {
		var collect func([]disk)
		collect = func(disks []disk) {
			for _, d := range disks {
				if strings.EqualFold(d.VolumeName, "cidata") && diskIdentifier.MatchString(d.DeviceIdentifier) {
					targets = append(targets, d.DeviceIdentifier)
				}
				collect(d.Partitions)
				collect(d.APFSVolumes)
			}
		}
		collect(listing.AllDisksAndPartitions)
	}
	if len(targets) == 0 {
		targets = []string{"/Volumes/CIDATA", "/Volumes/cidata"}
	}
	var mounted []string
	for _, device := range targets {
		if ctx.Err() != nil {
			return nil
		}
		var info struct {
			VolumeName     string
			MountPoint     string
			ReadOnlyVolume bool
		}
		if err := diskutilJSON(ctx, commands, &info, "info", "-plist", device); err != nil ||
			!strings.EqualFold(info.VolumeName, "cidata") || info.ReadOnlyVolume ||
			filepath.Dir(info.MountPoint) != "/Volumes" || filepath.Clean(info.MountPoint) != info.MountPoint {
			continue
		}
		mounted = append(mounted, info.MountPoint)
	}
	slices.Sort(mounted)
	return slices.Compact(mounted)
}
