//go:build linux

package omarchy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

// BundleAdapter implements target.Adapter for universal migration bundles on Omarchy.
type BundleAdapter struct {
	Runner         execx.Runner
	TargetHome     string
	OverwriteFiles bool
	DryRun         bool
}

func (BundleAdapter) ID() string { return "omarchy" }

func (BundleAdapter) Capabilities() target.Capabilities {
	return target.Capabilities{
		SupportsPackages:  true,
		SupportsRuntimes:  true,
		SupportsFiles:     true,
		SupportsSettings:  false,
		RequiresNetwork:   true,
		RequiresPrivilege: false,
		RollbackSupported: false,
	}
}

func (a BundleAdapter) Preflight(ctx context.Context, m manifest.Manifest) (target.PreflightReport, error) {
	if err := ctx.Err(); err != nil {
		return target.PreflightReport{}, err
	}
	rep := target.PreflightReport{
		TargetID:         a.ID(),
		NetworkUnchecked: true,
		Privileged:       os.Geteuid() == 0,
	}
	if _, err := exec.LookPath("pacman"); err != nil {
		rep.Warnings = append(rep.Warnings, "pacman not found in PATH")
	}
	rep.BindLinuxDestination(a.TargetHome)
	return rep, nil
}

func (a BundleAdapter) Plan(ctx context.Context, m manifest.Manifest, choices target.UserChoices) ([]target.Action, []string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var actions []target.Action
	if choices.OverwriteFiles != a.OverwriteFiles {
		return nil, nil, errors.New("restore overwrite policy differs from the adapter configuration")
	}
	var unsupported []string
	singleBoot := m.Source.OS == "linux" && slices.Contains(m.Source.Scopes, manifest.OmarchySingleBootScope)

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
			if singleBoot && app.ID == manifest.StableID("app", app.Source+"\x00"+app.Name) {
				switch {
				case app.Source == manifest.PacmanNativeSource && manifest.ValidPacmanPackage(app.Name):
					actions = append(actions, target.Action{
						ID: "pkg:" + app.Name, Kind: target.KindPackage, Title: "Install native package " + app.Name,
						TargetRef: "pacman:" + app.Name, Idempotent: true, RequiresNet: true,
					})
					continue
				case app.Source == manifest.FlathubSource && manifest.ValidFlatpakApp(app.Name):
					actions = append(actions, target.Action{
						ID: "flatpak:" + app.Name, Kind: target.KindPackage, Title: "Install verified Flathub app " + app.Name,
						TargetRef: "flatpak:" + app.Name, Idempotent: true, RequiresNet: true,
					})
					continue
				case app.Source == manifest.PacmanForeignSource || app.Source == manifest.OtherFlatpakSource:
					unsupported = append(unsupported, app.Name+": manual installation required for "+app.Source+" inventory")
					continue
				}
			}
			catalogID := strings.TrimPrefix(appID, "app:")
			entry, found := apps.Lookup(catalogID)
			if !found {
				unsupported = append(unsupported, fmt.Sprintf("%s (%s): no Omarchy mapping", app.ID, app.Name))
				continue
			}
			if route, ok := entry.Route("arch"); ok && route.Package != "" {
				actions = append(actions, target.Action{
					ID:          "pkg:" + route.Package,
					Kind:        target.KindPackage,
					Title:       "Install Arch package " + route.Package,
					TargetRef:   "pacman:" + route.Package,
					Idempotent:  true,
					RequiresNet: true,
				})
				continue
			}
			if route, ok := entry.Route("flatpak"); ok && route.Package != "" {
				actions = append(actions, target.Action{
					ID:          "flatpak:" + route.Package,
					Kind:        target.KindPackage,
					Title:       "Install Flathub app " + route.Package,
					TargetRef:   "flatpak:" + route.Package,
					Idempotent:  true,
					RequiresNet: true,
				})
				continue
			}
			unsupported = append(unsupported, fmt.Sprintf("%s (%s): manual installation required", app.ID, app.Name))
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
	if singleBoot {
		for _, id := range m.Selection.Settings {
			unsupported = append(unsupported, id+": manual settings restore required")
		}
		if m.Selection.Sensitive.Included {
			unsupported = append(unsupported, "encrypted archive: manual recovery or legacy vault import required")
		}
	}

	return actions, unsupported, nil
}

func (a BundleAdapter) Apply(ctx context.Context, bundleDir string, m manifest.Manifest, action target.Action) (target.ActionResult, error) {
	if err := ctx.Err(); err != nil {
		return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
	}
	if a.DryRun {
		return target.ActionResult{
			ActionID: action.ID,
			Status:   "skipped",
			Message:  "dry-run: " + action.Title,
		}, nil
	}

	switch action.Kind {
	case target.KindFile:
		if a.TargetHome == "" {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("target home directory is required for file restore")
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
		if pkg, ok := strings.CutPrefix(action.TargetRef, "pacman:"); ok {
			if !manifest.ValidPacmanPackage(pkg) {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("invalid native package name")
			}
			if a.Runner.Run(ctx, "pacman", "-Q", "--", pkg) == nil {
				return target.ActionResult{ActionID: action.ID, Status: "completed", Message: "already installed"}, nil
			}
			r := runner{ctx: ctx, commands: a.Runner}
			if err := r.commandUntilDone("sudo", "pacman", "-S", "--needed", "--noconfirm", "--", pkg); err != nil {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
			}
			return target.ActionResult{ActionID: action.ID, Status: "completed"}, nil
		}
		if appID, ok := strings.CutPrefix(action.TargetRef, "flatpak:"); ok {
			if !manifest.ValidFlatpakApp(appID) {
				return target.ActionResult{ActionID: action.ID, Status: "failed"}, errors.New("invalid Flatpak app ID")
			}
			r := runner{ctx: ctx, commands: a.Runner, home: a.TargetHome}
			if err := r.installFlatpaks(map[string][]string{appID: nil}); err != nil {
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
		if err := a.Runner.Run(ctx, "mise", "use", "-g", action.TargetRef); err != nil {
			return target.ActionResult{ActionID: action.ID, Status: "failed"}, err
		}
		return target.ActionResult{ActionID: action.ID, Status: "completed"}, nil

	default:
		return target.ActionResult{ActionID: action.ID, Status: "manual", Message: "manual step required"}, nil
	}
}
