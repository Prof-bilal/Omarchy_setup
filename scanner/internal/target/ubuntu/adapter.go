//go:build linux

// Package ubuntu implements the target.Adapter contract for supported Ubuntu releases.
package ubuntu

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

// SupportedRelease is the release covered by this adapter's package policy.
const SupportedRelease = "24.04"

// explicitAptPackages maps portable catalog IDs to verified Ubuntu apt package names.
// Ubuntu does not inherit Arch/Omarchy package names.
var explicitAptPackages = map[string]string{
	"git":     "git",
	"neovim":  "neovim",
	"ripgrep": "ripgrep",
	"fd":      "fd-find",
	"fzf":     "fzf",
	"tmux":    "tmux",
	"jq":      "jq",
	"btop":    "btop",
	"docker":  "docker.io",
}

var explicitFlatpakPackages = map[string]string{
	"obs": "com.obsproject.Studio",
}

// Adapter implements target.Adapter for Ubuntu.
type Adapter struct {
	Runner         execx.Runner
	System         fs.FS
	TargetHome     string
	OverwriteFiles bool
	DryRun         bool
}

func (Adapter) ID() string { return "ubuntu" }

func (Adapter) Capabilities() target.Capabilities {
	return target.Capabilities{
		SupportsPackages:  true,
		SupportsRuntimes:  true,
		SupportsFiles:     true,
		SupportsSettings:  false,
		RequiresNetwork:   true,
		RequiresPrivilege: true,
		RollbackSupported: false,
	}
}

func (a Adapter) Preflight(ctx context.Context, m manifest.Manifest) (target.PreflightReport, error) {
	if err := ctx.Err(); err != nil {
		return target.PreflightReport{}, err
	}
	rep := target.PreflightReport{
		TargetID:         a.ID(),
		NetworkUnchecked: true,
		Privileged:       os.Geteuid() == 0,
	}
	if err := target.CheckLinuxRelease(a.System, a.ID(), SupportedRelease); err != nil {
		rep.Blockers = append(rep.Blockers, err.Error())
	}
	if _, err := exec.LookPath("apt-get"); err != nil {
		rep.Warnings = append(rep.Warnings, "apt-get not found in PATH")
	}
	rep.BindLinuxDestination(a.TargetHome)
	return rep, nil
}

func (a Adapter) Plan(ctx context.Context, m manifest.Manifest, choices target.UserChoices) ([]target.Action, []string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var actions []target.Action
	if choices.OverwriteFiles != a.OverwriteFiles {
		return nil, nil, errors.New("restore overwrite policy differs from the adapter configuration")
	}
	var unsupported []string

	if !choices.SkipPackages {
		appIndex := map[string]manifest.Application{}
		for _, app := range m.Inventory.Applications {
			appIndex[app.ID] = app
		}
		for _, appID := range m.Selection.Applications {
			app, ok := appIndex[appID]
			if !ok {
				unsupported = append(unsupported, appID)
				continue
			}
			key := strings.TrimPrefix(appID, "app:")
			if pkg, ok := explicitAptPackages[key]; ok {
				actions = append(actions, target.Action{
					ID:           "apt:" + pkg,
					Kind:         target.KindPackage,
					Title:        "Install Ubuntu apt package " + pkg,
					TargetRef:    "apt:" + pkg,
					Idempotent:   true,
					RequiresNet:  true,
					RequiresRoot: true,
				})
				continue
			}
			if fp, ok := explicitFlatpakPackages[key]; ok {
				actions = append(actions, target.Action{
					ID:          "flatpak:" + fp,
					Kind:        target.KindPackage,
					Title:       "Install Flathub app " + fp,
					TargetRef:   "flatpak:" + fp,
					Idempotent:  true,
					RequiresNet: true,
				})
				continue
			}
			unsupported = append(unsupported, fmt.Sprintf("%s (%s): no verified Ubuntu package policy", app.ID, app.Name))
		}
	}

	toolIndex := map[string]manifest.DeveloperTool{}
	for _, t := range m.Inventory.DeveloperTools {
		toolIndex[t.ID] = t
	}
	for _, toolID := range m.Selection.DeveloperTools {
		dt, ok := toolIndex[toolID]
		if !ok {
			unsupported = append(unsupported, toolID)
			continue
		}
		if !target.ValidRuntimeRef(dt.Name + "@" + dt.Version) {
			unsupported = append(unsupported, toolID+": manual runtime installation required")
			continue
		}
		actions = append(actions, target.Action{
			ID:          "runtime:" + dt.Name + "@" + dt.Version,
			Kind:        target.KindRuntime,
			Title:       fmt.Sprintf("Install %s %s via mise", dt.Name, dt.Version),
			TargetRef:   dt.Name + "@" + dt.Version,
			Idempotent:  true,
			RequiresNet: true,
		})
	}

	if !choices.SkipFiles {
		for _, f := range m.Selection.Files {
			actions = append(actions, target.Action{
				ID:         "file:" + f.ID,
				Kind:       target.KindFile,
				Title:      "Restore " + f.DisplayPath,
				TargetRef:  f.DisplayPath,
				Idempotent: true,
			})
		}
	}

	for _, id := range m.Selection.Settings {
		unsupported = append(unsupported, id+": manual settings restore required")
	}
	for _, id := range m.Selection.Repositories {
		unsupported = append(unsupported, id+": manual repository restore required")
	}
	if m.Selection.Sensitive.Included {
		unsupported = append(unsupported, "sensitive archive: manual recovery required")
	}
	return actions, unsupported, nil
}

func (a Adapter) Apply(ctx context.Context, bundleDir string, m manifest.Manifest, action target.Action) (target.ActionResult, error) {
	if err := ctx.Err(); err != nil {
		return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
	}
	if a.DryRun {
		return target.ActionResult{ActionID: action.ID, Status: "skipped", Message: "dry-run: " + action.Title}, nil
	}

	switch action.Kind {
	case target.KindFile:
		if a.TargetHome == "" {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("target home directory is required")
		}
		var fileEntry *manifest.File
		for i := range m.Selection.Files {
			if m.Selection.Files[i].DisplayPath == action.TargetRef {
				fileEntry = &m.Selection.Files[i]
				break
			}
		}
		if fileEntry == nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, fmt.Errorf("file %s not found in manifest", action.TargetRef)
		}
		root, err := os.OpenRoot(bundleDir)
		if err != nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
		}
		defer root.Close()
		if err := payload.RestoreFile(ctx, root, fileEntry.SHA256, fileEntry.Size, a.TargetHome, fileEntry.DisplayPath, a.OverwriteFiles); err != nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
		}
		return target.ActionResult{ActionID: action.ID, Status: "completed"}, nil

	case target.KindPackage:
		if a.Runner == nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("command runner is required")
		}
		if pkg, ok := strings.CutPrefix(action.TargetRef, "apt:"); ok {
			if !slices.Contains(slices.Collect(maps.Values(explicitAptPackages)), pkg) {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("package is outside the target policy")
			}
			if err := a.Runner.Run(ctx, "apt-get", "install", "-y", "--no-remove", "--", pkg); err != nil {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
			}
			return target.ActionResult{ActionID: action.ID, Status: "completed"}, nil
		}
		if appID, ok := strings.CutPrefix(action.TargetRef, "flatpak:"); ok {
			if !slices.Contains(slices.Collect(maps.Values(explicitFlatpakPackages)), appID) {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("Flatpak is outside the target policy")
			}
			if err := a.Runner.Run(ctx, "flatpak", "install", "--user", "-y", "--", "flathub", appID); err != nil {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
			}
			return target.ActionResult{ActionID: action.ID, Status: "completed"}, nil
		}
		return target.ActionResult{ActionID: action.ID, Status: "failed"}, fmt.Errorf("unsupported package ref: %s", action.TargetRef)

	case target.KindRuntime:
		if !target.ValidRuntimeRef(action.TargetRef) {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("runtime is outside the target policy")
		}
		if a.Runner == nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("command runner is required")
		}
		if err := a.Runner.Run(ctx, "mise", "use", "-g", "--", action.TargetRef); err != nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
		}
		return target.ActionResult{ActionID: action.ID, Status: "completed"}, nil

	default:
		return target.ActionResult{ActionID: action.ID, Status: "manual", Message: "manual step required"}, nil
	}
}
