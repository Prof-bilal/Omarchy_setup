package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
)

type ExportRequest struct {
	OutputDir  string
	Inventory  Inventory
	AppPlan    apps.Plan
	Vault      []vault.Entry
	Passphrase string
}

type ExportResult struct {
	Directory   string
	Diagnostics []Diagnostic
}

type ExportService struct{}

func (ExportService) Export(ctx context.Context, req ExportRequest, report func(ProgressEvent)) (ExportResult, error) {
	if strings.TrimSpace(req.OutputDir) == "" {
		return ExportResult{}, errors.New("export directory is required")
	}
	if err := ctx.Err(); err != nil {
		return ExportResult{}, err
	}
	dest := filepath.Join(req.OutputDir, profile.Directory)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return ExportResult{}, errors.New("output already exists or is inaccessible")
	}
	stage, err := os.MkdirTemp(req.OutputDir, ".omarchy-setup-*")
	if err != nil {
		return ExportResult{}, err
	}
	defer os.RemoveAll(stage)
	result := ExportResult{Diagnostics: []Diagnostic{}}
	// A style path is valid only when this export stages the matching asset.
	req.Inventory.Style.Wallpaper = ""
	if report != nil {
		report(ProgressEvent{Phase: "bundle", Status: "running"})
	}
	if req.Inventory.Wallpaper != "" {
		ext := strings.ToLower(filepath.Ext(req.Inventory.Wallpaper))
		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp":
			root, err := os.OpenRoot(filepath.Dir(req.Inventory.Wallpaper))
			if err != nil {
				result.Diagnostics = append(result.Diagnostics, exportDiagnostic("Wallpaper could not be read"))
			} else {
				image, readErr := profile.Read(root, filepath.Base(req.Inventory.Wallpaper), profile.MaxWallpaper)
				_ = root.Close()
				if readErr != nil {
					result.Diagnostics = append(result.Diagnostics, exportDiagnostic("Wallpaper could not be read"))
				} else {
					req.Inventory.Style.Wallpaper = "backgrounds/wallpaper" + ext
					if err := os.Mkdir(filepath.Join(stage, "backgrounds"), 0700); err != nil {
						return result, err
					}
					if err := os.WriteFile(filepath.Join(stage, filepath.FromSlash(req.Inventory.Style.Wallpaper)), image, 0600); err != nil {
						return result, err
					}
				}
			}
		default:
			result.Diagnostics = append(result.Diagnostics, exportDiagnostic("Wallpaper format is unsupported"))
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := req.Inventory.Setup.Validate(); err != nil {
		return result, err
	}
	if err := req.Inventory.Style.Validate(); err != nil {
		return result, err
	}
	if len(req.AppPlan.Choices) > 0 {
		if err := req.AppPlan.Validate(); err != nil {
			return result, err
		}
	}
	if err := profile.WriteJSON(filepath.Join(stage, "setup_profile.json"), req.Inventory.Setup); err != nil {
		return result, err
	}
	if err := profile.WriteJSON(filepath.Join(stage, "style_profile.json"), req.Inventory.Style); err != nil {
		return result, err
	}
	if len(req.AppPlan.Choices) > 0 {
		if err := profile.WriteJSON(filepath.Join(stage, apps.PlanFile), req.AppPlan); err != nil {
			return result, err
		}
	}
	if len(req.Vault) > 0 {
		if req.Passphrase == "" {
			return result, errors.New("vault passphrase is required")
		}
		f, err := os.OpenFile(filepath.Join(stage, "vault.age"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return result, err
		}
		packErr := vault.Pack(f, req.Passphrase, req.Vault)
		syncErr := f.Sync()
		closeErr := f.Close()
		if err := errors.Join(packErr, syncErr, closeErr); err != nil {
			return result, err
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	lock := dest + ".lock"
	if err := os.Mkdir(lock, 0700); err != nil {
		return result, err
	}
	defer os.Remove(lock)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return result, errors.New("output appeared during export")
	}
	if err := os.Rename(stage, dest); err != nil {
		return result, err
	}
	result.Directory = dest
	if report != nil {
		report(ProgressEvent{Phase: "bundle", Status: "completed", At: time.Now().UTC()})
	}
	return result, nil
}

func exportDiagnostic(message string) Diagnostic {
	return Diagnostic{Severity: "warning", Category: "wallpaper", Message: message}
}
