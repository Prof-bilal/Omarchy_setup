package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

func TestDarwinUniversalExportPreservesDetectedInventory(t *testing.T) {
	dir := t.TempDir()
	service := ExportService{}
	result, err := service.ExportUniversal(context.Background(), UniversalExportRequest{
		OutputDir: dir,
		Inventory: Inventory{
			SourceVersion: "15.3.1",
			Setup: profile.Setup{
				Version: 1, Source: "darwin", Hardware: profile.Hardware{GPU: "apple", Scale: 2},
				Apps: []string{}, Runtimes: map[string]string{}, Repos: []profile.Repo{}, AI: []profile.AI{},
			},
			Style: profile.Style{Version: 1, Mode: "dark", Bar: "bottom"},
			DetectedApps: []apps.Detected{
				{ID: "cask:example", Name: "Example"},
				{ID: "cask:example", Name: "Example"},
			},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	inspected, err := service.InspectBundle(context.Background(), result.Directory)
	if err != nil {
		t.Fatal(err)
	}
	m := inspected.Manifest
	if m.Source.OS != "darwin" || m.Source.OSVersion != "15.3.1" || len(m.Inventory.Applications) != 1 ||
		m.Inventory.Applications[0].Source != "cask" || len(m.Selection.Applications) != 0 {
		t.Fatalf("unexpected application inventory or selection: %+v %+v", m.Inventory.Applications, m.Selection.Applications)
	}
}

func TestExportServicePublishesValidatedLegacyBundle(t *testing.T) {
	base := t.TempDir()
	wallpaper := filepath.Join(base, "wallpaper.png")
	if err := os.WriteFile(wallpaper, []byte("fixture wallpaper"), 0600); err != nil {
		t.Fatal(err)
	}
	inventory := Inventory{
		Setup: profile.Setup{
			Version: 1, Source: "windows", Hardware: profile.Hardware{GPU: "unknown", Scale: 1},
			Apps: []string{}, Runtimes: map[string]string{}, Repos: []profile.Repo{}, AI: []profile.AI{},
		},
		Style:     profile.Style{Version: 1, Mode: "dark", Bar: "top"},
		Wallpaper: wallpaper,
	}
	var events []ProgressEvent
	result, err := (ExportService{}).Export(context.Background(), ExportRequest{OutputDir: base, Inventory: inventory}, func(event ProgressEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Directory != filepath.Join(base, profile.Directory) || len(events) != 2 || events[1].Status != "completed" {
		t.Fatalf("result=%+v events=%+v", result, events)
	}
	root, err := os.OpenRoot(result.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	style, err := profile.Decode[profile.Style](root, "style_profile.json")
	if err != nil || style.Wallpaper != "backgrounds/wallpaper.png" {
		t.Fatalf("style=%+v err=%v", style, err)
	}
	data, err := profile.Read(root, style.Wallpaper, profile.MaxWallpaper)
	if err != nil || string(data) != "fixture wallpaper" {
		t.Fatalf("wallpaper=%q err=%v", data, err)
	}
	if _, err := (ExportService{}).Export(context.Background(), ExportRequest{OutputDir: base, Inventory: inventory}, nil); err == nil {
		t.Fatal("existing bundle was replaced")
	}
}

func TestExportServiceDoesNotPublishCanceledBundle(t *testing.T) {
	base := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (ExportService{}).Export(ctx, ExportRequest{OutputDir: base}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, profile.Directory)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled export published output: %v", err)
	}
}

func TestExportClearsUnstagedWallpaperReference(t *testing.T) {
	base := t.TempDir()
	inventory := Inventory{
		Setup: profile.Setup{
			Version: 1, Source: "windows", Hardware: profile.Hardware{GPU: "unknown", Scale: 1},
			Apps: []string{}, Runtimes: map[string]string{}, Repos: []profile.Repo{}, AI: []profile.AI{},
		},
		Style:     profile.Style{Version: 1, Mode: "dark", Bar: "top", Wallpaper: "backgrounds/missing.png"},
		Wallpaper: filepath.Join(base, "missing.png"),
	}
	result, err := (ExportService{}).Export(context.Background(), ExportRequest{OutputDir: base, Inventory: inventory}, nil)
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(result.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	style, err := profile.Decode[profile.Style](root, "style_profile.json")
	if err != nil || style.Wallpaper != "" {
		t.Fatalf("style wallpaper=%q err=%v", style.Wallpaper, err)
	}
}
