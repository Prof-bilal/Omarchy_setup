// Package macos collects hardware, application, appearance, and developer inventory on macOS without cgo.
package macos

import (
	"context"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

// Snapshot aggregates non-destructive macOS inventory probes.
type Snapshot struct {
	OSVersion   string
	Arch        string
	IsAppleT2   bool
	FileVaultOn bool
	GPU         string
	Scale       int
	ThemeMode   string
	BarPosition string
	Wallpaper   string
	Font        string
	FontSize    float64
	Apps        []apps.Detected
	Notes       []string
}

// Collect runs all macOS inventory probes using the supplied command runner.
func Collect(ctx context.Context, commands execx.Runner, home string) Snapshot {
	snap := Snapshot{
		GPU:         "unknown",
		Scale:       1,
		ThemeMode:   "light",
		BarPosition: "top",
	}
	probeHardware(ctx, commands, &snap)
	probeApplications(ctx, commands, home, &snap)
	probeConfiguration(ctx, commands, home, &snap)
	return snap
}
