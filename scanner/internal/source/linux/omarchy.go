// Package linux collects system packages, runtimes, locale, and disk topology from an existing Omarchy/Arch host.
package linux

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

// DiskDevice represents a physical disk or partition from lsblk -J.
type DiskDevice struct {
	Name       string       `json:"name"`
	Path       string       `json:"path"`
	Size       int64        `json:"size"`
	Type       string       `json:"type"`
	FSType     string       `json:"fstype"`
	MountPoint string       `json:"mountpoint"`
	PKName     string       `json:"pkname"`
	Model      string       `json:"model"`
	Tran       string       `json:"tran"`
	Hotplug    bool         `json:"hotplug"`
	Children   []DiskDevice `json:"children,omitempty"`
}

// OmarchySnapshot captures the installed state of an existing Omarchy system.
type OmarchySnapshot struct {
	OfficialPackages []string          `json:"official_packages"`
	AURPackages      []string          `json:"aur_packages"`
	Flatpaks         []Flatpak         `json:"flatpaks"`
	MiseRuntimes     map[string]string `json:"mise_runtimes"`
	SystemFiles      map[string][]byte `json:"-"`
	Hostname         string            `json:"hostname"`
	Locale           string            `json:"locale"`
	Keymap           string            `json:"keymap"`
	Timezone         string            `json:"timezone"`
	Disks            []DiskDevice      `json:"disks"`
}

type Flatpak struct {
	ID     string
	Origin string
}

// CollectOmarchySnapshot gathers installed packages, runtimes, system identity, and lsblk topology.
func CollectOmarchySnapshot(ctx context.Context, runner execx.Runner) (OmarchySnapshot, error) {
	snap := OmarchySnapshot{
		MiseRuntimes: map[string]string{},
		SystemFiles:  map[string][]byte{},
		Hostname:     "omarchy",
		Locale:       "en_US.UTF-8",
		Keymap:       "us",
		Timezone:     "UTC",
	}

	if runner == nil {
		runner = execx.OSRunner{}
	}
	out, err := runner.Output(ctx, "pacman", "-Qqen")
	if err != nil {
		return snap, fmt.Errorf("could not collect native packages: %w", err)
	}
	snap.OfficialPackages = splitNonEmptyLines(string(out))
	if len(snap.OfficialPackages) == 0 {
		return snap, errors.New("native package inventory is empty")
	}
	out, err = runner.Output(ctx, "pacman", "-Qqem")
	if err != nil {
		var exit *exec.ExitError
		// pacman uses exit 1 for an empty query result.
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(exit.Stderr) != 0 || len(out) != 0 {
			return snap, fmt.Errorf("could not collect foreign packages: %w", err)
		}
	}
	snap.AURPackages = splitNonEmptyLines(string(out))
	out, err = runner.Output(ctx, "flatpak", "list", "--app", "--columns=application,origin")
	if err != nil && !errors.Is(err, exec.ErrNotFound) {
		return snap, fmt.Errorf("could not collect Flatpak apps: %w", err)
	}
	for _, line := range splitNonEmptyLines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) > 2 {
			return snap, errors.New("invalid Flatpak inventory row")
		}
		origin := ""
		if len(fields) == 2 {
			origin = fields[1]
		}
		snap.Flatpaks = append(snap.Flatpaks, Flatpak{ID: fields[0], Origin: origin})
	}
	out, err = runner.Output(ctx, "mise", "ls", "--json")
	if err != nil && !errors.Is(err, exec.ErrNotFound) {
		return snap, fmt.Errorf("could not collect mise runtimes: %w", err)
	}
	if err == nil && !parseMiseJSON(out, snap.MiseRuntimes) {
		return snap, errors.New("invalid mise runtime inventory")
	}
	out, err = runner.Output(ctx, "lsblk", "-J", "-b", "-o", "NAME,PATH,SIZE,TYPE,FSTYPE,MOUNTPOINT,PKNAME,MODEL,TRAN,HOTPLUG")
	if err != nil {
		return snap, fmt.Errorf("could not collect disk topology: %w", err)
	}
	var parsed struct {
		BlockDevices []DiskDevice `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return snap, fmt.Errorf("invalid disk topology: %w", err)
	}
	snap.Disks = parsed.BlockDevices

	for _, name := range []string{"hostname", "locale.conf", "vconsole.conf"} {
		if b, err := os.ReadFile("/etc/" + name); err == nil {
			snap.SystemFiles["system/etc/"+name] = append([]byte(nil), b...)
		}
	}
	if b, err := os.ReadFile("/etc/hostname"); err == nil {
		if h := strings.TrimSpace(string(b)); h != "" {
			snap.Hostname = h
		}
	}
	if b, err := os.ReadFile("/etc/locale.conf"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if val, ok := strings.CutPrefix(strings.TrimSpace(line), "LANG="); ok {
				snap.Locale = strings.Trim(val, `"'`)
				break
			}
		}
	}
	if b, err := os.ReadFile("/etc/vconsole.conf"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if val, ok := strings.CutPrefix(strings.TrimSpace(line), "KEYMAP="); ok {
				snap.Keymap = strings.Trim(val, `"'`)
				break
			}
		}
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if idx := strings.Index(target, "zoneinfo/"); idx >= 0 {
			snap.Timezone = filepath.ToSlash(target[idx+len("zoneinfo/"):])
		}
	}

	return snap, ctx.Err()
}

func splitNonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseMiseJSON(data []byte, dst map[string]string) bool {
	var raw map[string][]struct {
		Version   string `json:"version"`
		Installed bool   `json:"installed"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	for tool, versions := range raw {
		for _, v := range versions {
			if v.Installed && v.Version != "" {
				dst[tool] = v.Version
				break
			}
		}
	}
	return raw != nil
}
