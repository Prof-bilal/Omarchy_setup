package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/linux"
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

// UniversalExportRequest configures a Phase 4 verified migration-bundle export.
type UniversalExportRequest struct {
	OmarchySnapshot *linux.OmarchySnapshot
	ExpectedFiles   *selection.Result
	Resume          string
	OutputDir       string
	SourceRoot      string
	RelPaths        []string
	Inventory       Inventory
	AppPlan         apps.Plan
	Vault           []vault.Entry
	Passphrase      string
}

// ExportUniversal converts inventory to a v1 manifest, streams selected files, and verifies read-back.
func (ExportService) ExportUniversal(ctx context.Context, req UniversalExportRequest, report func(ProgressEvent)) (bundle.ExportResult, error) {
	if report != nil {
		report(ProgressEvent{Phase: "universal-bundle", Status: "running", At: time.Now().UTC()})
	}
	var planPtr *apps.Plan
	if len(req.AppPlan.Choices) > 0 {
		planPtr = &req.AppPlan
	}
	m, err := manifest.FromLegacy(req.Inventory.Setup, &req.Inventory.Style, planPtr)
	if err != nil {
		return bundle.ExportResult{}, err
	}
	if m.Source.OS == "darwin" {
		version := apps.Label(req.Inventory.SourceVersion)
		if len(version) <= 128 {
			m.Source.OSVersion = version
		}
		seen := map[string]bool{}
		for _, detected := range req.Inventory.DetectedApps {
			source, _, ok := strings.Cut(detected.ID, ":")
			if !ok || (source != "brew" && source != "cask" && source != "bundle" && source != "mas") {
				continue
			}
			id := manifest.StableID("app", strings.ToLower(detected.ID))
			name, publisher := apps.Label(detected.Name), apps.Label(detected.Publisher)
			if seen[id] || name == "" || len(name) > 256 || len(publisher) > 256 {
				continue
			}
			seen[id] = true
			m.Inventory.Applications = append(m.Inventory.Applications, manifest.Application{
				ID: id, Name: name, Publisher: publisher, Source: source, Confidence: "exact-id",
			})
		}
		slices.SortFunc(m.Inventory.Applications, func(a, b manifest.Application) int {
			return strings.Compare(a.ID, b.ID)
		})
	}
	if req.OmarchySnapshot != nil {
		if err := addOmarchySnapshot(&m, *req.OmarchySnapshot); err != nil {
			return bundle.ExportResult{}, err
		}
	}
	res, err := bundle.Export(ctx, bundle.ExportRequest{
		ExpectedFiles:   req.ExpectedFiles,
		Resume:          req.Resume,
		OutputDir:       req.OutputDir,
		SourceRoot:      req.SourceRoot,
		RelPaths:        req.RelPaths,
		Policy:          selection.DefaultPolicy(),
		BaseManifest:    m,
		VaultEntries:    req.Vault,
		VaultPassphrase: req.Passphrase,
	})
	if err != nil {
		return bundle.ExportResult{}, err
	}
	if report != nil {
		report(ProgressEvent{Phase: "universal-bundle", Status: "completed", At: time.Now().UTC()})
	}
	return res, nil
}

func addOmarchySnapshot(m *manifest.Manifest, snapshot linux.OmarchySnapshot) error {
	if m.Source.OS != "linux" || len(snapshot.OfficialPackages) == 0 {
		return errors.New("single-boot export requires native Linux package inventory")
	}
	m.Source.Scopes = append(m.Source.Scopes, manifest.OmarchySingleBootScope)
	m.Inventory.Applications = []manifest.Application{}
	m.Selection.Applications = []string{}
	seen := map[string]bool{}
	add := func(name, source string) {
		id := manifest.StableID("app", source+"\x00"+name)
		if seen[id] {
			return
		}
		seen[id] = true
		m.Inventory.Applications = append(m.Inventory.Applications, manifest.Application{
			ID: id, Name: name, Source: source, Confidence: "exact-id",
		})
		m.Selection.Applications = append(m.Selection.Applications, id)
	}
	for _, group := range []struct {
		source string
		names  []string
	}{
		{manifest.PacmanNativeSource, snapshot.OfficialPackages},
		{manifest.PacmanForeignSource, snapshot.AURPackages},
	} {
		for _, name := range group.names {
			if !manifest.ValidPacmanPackage(name) {
				return errors.New("package inventory contains an invalid pacman name")
			}
			add(name, group.source)
		}
	}
	for _, app := range snapshot.Flatpaks {
		if !manifest.ValidFlatpakApp(app.ID) {
			return errors.New("package inventory contains an invalid Flatpak application ID")
		}
		source := manifest.OtherFlatpakSource
		if app.Origin == "flathub" || app.Origin == "omarchy-setup-flathub-verified" {
			source = manifest.FlathubSource
		}
		add(app.ID, source)
	}
	slices.Sort(m.Selection.Applications)
	slices.SortFunc(m.Inventory.Applications, func(a, b manifest.Application) int {
		return strings.Compare(a.ID, b.ID)
	})
	omittedRuntime := false
	for tool, version := range snapshot.MiseRuntimes {
		if !manifest.ValidPacmanPackage(tool) || !manifest.ValidPacmanPackage(version) {
			omittedRuntime = true
			continue
		}
		found := false
		for i := range m.Inventory.DeveloperTools {
			item := &m.Inventory.DeveloperTools[i]
			if item.Name == tool {
				item.Source, item.Version = "mise", version
				found = true
				break
			}
		}
		if !found {
			id := manifest.StableID("runtime", tool)
			m.Inventory.DeveloperTools = append(m.Inventory.DeveloperTools, manifest.DeveloperTool{
				ID: id, Name: tool, Source: "mise", Version: version, Confidence: "version-detected",
			})
			m.Selection.DeveloperTools = append(m.Selection.DeveloperTools, id)
		}
	}
	if omittedRuntime {
		m.Omissions = append(m.Omissions, manifest.Omission{Category: "developer-tools", Reason: "unsupported"})
	}
	slices.Sort(m.Selection.DeveloperTools)
	slices.SortFunc(m.Inventory.DeveloperTools, func(a, b manifest.DeveloperTool) int {
		return strings.Compare(a.ID, b.ID)
	})
	return nil
}

// InspectBundle validates and verifies an existing migration-bundle directory.
func (ExportService) InspectBundle(ctx context.Context, bundleDir string) (bundle.InspectResult, error) {
	return bundle.Inspect(ctx, bundleDir)
}
