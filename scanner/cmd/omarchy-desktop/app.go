package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/scan"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx       context.Context
	mu        sync.Mutex
	operation context.CancelFunc
}

func NewApp() *App                         { return &App{} }
func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) beginOperation() (context.Context, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.operation != nil {
		return nil, nil, errors.New("an operation is already running")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.operation = cancel
	return ctx, func() {
		cancel()
		a.mu.Lock()
		a.operation = nil
		a.mu.Unlock()
	}, nil
}

type SystemInfo struct{ OS, Home string }

func (a *App) GetSystemInfo() (SystemInfo, error) {
	home, err := os.UserHomeDir()
	return SystemInfo{OS: runtime.GOOS, Home: home}, err
}

func (a *App) ChooseDirectory(title string) (string, error) {
	return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: title})
}

func relativePaths(root string, selected []string) ([]string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(selected))
	seen := map[string]bool{}
	for _, path := range selected {
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			return nil, errors.New("selected paths must be inside the source home")
		}
		if !seen[rel] {
			seen[rel] = true
			result = append(result, rel)
		}
	}
	return result, nil
}

func (a *App) ChooseFiles(sourceRoot string) ([]string, error) {
	selected, err := wailsruntime.OpenMultipleFilesDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Choose files inside the source home", DefaultDirectory: sourceRoot,
	})
	if err != nil || len(selected) == 0 {
		return nil, err
	}
	return relativePaths(sourceRoot, selected)
}

func (a *App) ChooseFolder(sourceRoot string) ([]string, error) {
	selected, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Choose a folder inside the source home", DefaultDirectory: sourceRoot,
	})
	if err != nil || selected == "" {
		return nil, err
	}
	return relativePaths(sourceRoot, []string{selected})
}

type DirectoryEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Directory bool   `json:"directory"`
	Size      int64  `json:"size"`
}

func (a *App) BrowseDirectory(sourceRoot, relative string) ([]DirectoryEntry, error) {
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	rel := filepath.Clean(filepath.FromSlash(relative))
	if rel == "" {
		rel = "."
	}
	if rel != "." && !filepath.IsLocal(rel) {
		return nil, errors.New("directory must stay inside the source home")
	}
	for current := rel; current != "."; current = filepath.Dir(current) {
		info, err := root.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("symbolic links are not browsable")
		}
		if current == rel && !info.IsDir() {
			return nil, errors.New("selected path is not a directory")
		}
	}
	dir, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	children, err := dir.ReadDir(1001)
	if err != nil {
		return nil, err
	}
	if len(children) > 1000 {
		return nil, errors.New("directory has more than 1000 entries; choose the folder directly or narrow the selection")
	}
	entries := make([]DirectoryEntry, 0, len(children))
	for _, child := range children {
		info, err := child.Info()
		if err != nil || info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		childPath := child.Name()
		if rel != "." {
			childPath = filepath.Join(rel, childPath)
		}
		childPath = filepath.ToSlash(childPath)
		entries = append(entries, DirectoryEntry{Name: child.Name(), Path: childPath, Directory: info.IsDir(), Size: info.Size()})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Directory != entries[j].Directory {
			return entries[i].Directory
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

func (a *App) Scan() (engine.Inventory, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return engine.Inventory{}, err
	}
	ctx, done, err := a.beginOperation()
	if err != nil {
		return engine.Inventory{}, err
	}
	defer done()
	return (engine.ScanService{Scanner: scan.Collector{}}).Scan(ctx, engine.ScanRequest{Home: home}, func(event engine.ProgressEvent) {
		wailsruntime.EventsEmit(a.ctx, "scan:progress", event)
	})
}

func selectApps(inventory engine.Inventory, selected []string) engine.Inventory {
	wanted := make(map[string]bool, len(selected))
	for _, id := range selected {
		wanted[id] = true
	}
	canonical := map[string]bool{}
	for _, detected := range inventory.DetectedApps {
		if wanted[detected.ID] {
			if entry, ok := apps.Match(apps.Catalog(), detected); ok {
				canonical[entry.ID] = true
			}
		}
	}
	kept := inventory.DetectedApps[:0]
	for _, detected := range inventory.DetectedApps {
		if wanted[detected.ID] {
			kept = append(kept, detected)
		}
	}
	inventory.DetectedApps = kept
	keptIDs := inventory.Setup.Apps[:0]
	for _, id := range inventory.Setup.Apps {
		if canonical[id] {
			keptIDs = append(keptIDs, id)
		}
	}
	inventory.Setup.Apps = keptIDs
	return inventory
}

func selectDeveloperItems(inventory engine.Inventory, selectedRuntimes, selectedRepos []string) (engine.Inventory, error) {
	runtimes := make(map[string]bool, len(selectedRuntimes))
	for _, name := range selectedRuntimes {
		if _, ok := inventory.Setup.Runtimes[name]; !ok {
			return engine.Inventory{}, errors.New("runtime selection changed since scan")
		}
		runtimes[name] = true
	}
	for name := range inventory.Setup.Runtimes {
		if !runtimes[name] {
			delete(inventory.Setup.Runtimes, name)
		}
	}

	repos := make(map[string]bool, len(selectedRepos))
	for _, id := range selectedRepos {
		repos[id] = true
	}
	kept := inventory.Setup.Repos[:0]
	for _, repo := range inventory.Setup.Repos {
		id := repo.Remote + "\x00" + repo.Path
		if repos[id] {
			kept = append(kept, repo)
			delete(repos, id)
		}
	}
	if len(repos) != 0 {
		return engine.Inventory{}, errors.New("repository selection changed since scan")
	}
	inventory.Setup.Repos = kept
	return inventory, nil
}

func (a *App) InspectBundle(dir string) (bundle.InspectResult, error) {
	return (engine.ExportService{}).InspectBundle(a.ctx, dir)
}

type ExportResult struct {
	Directory      string `json:"directory"`
	BundleID       string `json:"bundle_id"`
	ManifestDigest string `json:"manifest_digest"`
	Files          int    `json:"files"`
	Sensitive      bool   `json:"sensitive"`
}

type FileEstimate struct {
	Files     int      `json:"files"`
	Bytes     int64    `json:"bytes"`
	Omissions []string `json:"omissions"`
}

type CompatibilityReview struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Known      bool         `json:"known"`
	Note       string       `json:"note,omitempty"`
	Routes     []apps.Route `json:"routes"`
	Sources    []string     `json:"sources,omitempty"`
	VerifiedOn string       `json:"verified_on,omitempty"`
}

func (a *App) ReviewCompatibility(detected []apps.Detected) []CompatibilityReview {
	catalog := apps.Catalog()
	result := make([]CompatibilityReview, 0, len(detected))
	for _, app := range detected {
		entry, ok := apps.Match(catalog, app)
		review := CompatibilityReview{ID: app.ID, Name: app.Name, Known: ok, Routes: []apps.Route{}}
		if ok {
			review.Note, review.Routes, review.Sources, review.VerifiedOn = entry.Note, entry.Routes, entry.Sources, entry.VerifiedOn
		}
		result = append(result, review)
	}
	return result
}

func (a *App) EstimateFiles(sourceRoot string, paths []string) (FileEstimate, error) {
	selected, err := selection.Build(a.ctx, sourceRoot, paths, selection.DefaultPolicy())
	if err != nil {
		return FileEstimate{}, err
	}
	result := FileEstimate{Files: len(selected.Candidates), Bytes: selected.TotalBytes, Omissions: []string{}}
	for _, omission := range selected.Omissions {
		result.Omissions = append(result.Omissions, omission.Reason)
	}
	return result, nil
}

func (a *App) ExportBundle(sourceRoot, outputDir string, paths, selectedApps, selectedRuntimes, selectedRepos []string, includeSensitive bool, passphrase string) (ExportResult, error) {
	if len(paths) == 0 {
		return ExportResult{}, errors.New("select at least one source-relative file or folder")
	}
	if includeSensitive && strings.TrimSpace(passphrase) == "" {
		return ExportResult{}, errors.New("vault passphrase is required when including sensitive content")
	}
	if !includeSensitive && passphrase != "" {
		return ExportResult{}, errors.New("passphrase supplied without sensitive-content consent")
	}
	ctx, done, err := a.beginOperation()
	if err != nil {
		return ExportResult{}, err
	}
	defer done()
	inventory, err := (engine.ScanService{Scanner: scan.Collector{}}).Scan(ctx, engine.ScanRequest{Home: sourceRoot}, nil)
	if err != nil {
		return ExportResult{}, err
	}
	valid := map[string]bool{}
	for _, detected := range inventory.DetectedApps {
		valid[detected.ID] = true
	}
	for _, id := range selectedApps {
		if !valid[id] {
			return ExportResult{}, errors.New("application selection changed since scan")
		}
	}
	inventory = selectApps(inventory, selectedApps)
	inventory, err = selectDeveloperItems(inventory, selectedRuntimes, selectedRepos)
	if err != nil {
		return ExportResult{}, err
	}
	var sensitive []vault.Entry
	if includeSensitive {
		sensitive, err = vault.CollectContext(ctx, []string{sourceRoot}, execx.OSRunner{})
		if err != nil {
			return ExportResult{}, err
		}
		if len(sensitive) == 0 {
			return ExportResult{}, errors.New("no supported sensitive content was found to encrypt")
		}
	}
	exported, err := (engine.ExportService{}).ExportUniversal(ctx, engine.UniversalExportRequest{
		OutputDir: outputDir, SourceRoot: sourceRoot, RelPaths: paths, Inventory: inventory,
		Vault: sensitive, Passphrase: passphrase,
	}, func(event engine.ProgressEvent) {
		wailsruntime.EventsEmit(a.ctx, "export:progress", event)
	})
	if err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Directory: exported.Directory, BundleID: exported.Manifest.BundleID,
		ManifestDigest: exported.Manifest.Integrity.ManifestDigest, Files: len(exported.Manifest.Selection.Files),
		Sensitive: exported.Manifest.Selection.Sensitive.Included}, nil
}

func (a *App) BuildPlan(dir, targetID string, choices target.UserChoices) (restore.Plan, error) {
	adapter, err := targetAdapter(targetID)
	if err != nil {
		return restore.Plan{}, err
	}
	return restore.BuildPlan(a.ctx, dir, adapter, choices)
}

func (a *App) Restore(dir string, plan restore.Plan, approved bool) (restore.Report, error) {
	if !approved {
		return restore.Report{}, restore.ErrApprovalRequired
	}
	adapter, err := targetAdapter(plan.TargetID)
	if err != nil {
		return restore.Report{}, err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return restore.Report{}, err
	}
	statePath := filepath.Join(configDir, "omarchy-migration", "restore-state.json")
	ctx, done, err := a.beginOperation()
	if err != nil {
		return restore.Report{}, err
	}
	defer done()
	return restore.Execute(ctx, dir, adapter, plan, statePath, true, func(event restore.Event) {
		wailsruntime.EventsEmit(a.ctx, "restore:progress", event)
	})
}

type VaultFileResult struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type VaultRestoreReport struct {
	Results []VaultFileResult `json:"results"`
}

func ensureVaultParent(root *os.Root, parent string) error {
	current := ""
	for _, part := range strings.Split(filepath.ToSlash(parent), "/") {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, filepath.FromSlash(part))
		info, err := root.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := root.Mkdir(current, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			info, err = root.Lstat(current)
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errors.New("vault destination parent is not a safe directory")
		}
	}
	return nil
}

func (a *App) RestoreVault(dir, passphrase string, approved bool) (VaultRestoreReport, error) {
	if runtime.GOOS != "linux" {
		return VaultRestoreReport{}, errors.New("encrypted vault import is supported only on Linux targets")
	}
	if !approved {
		return VaultRestoreReport{}, restore.ErrApprovalRequired
	}
	if strings.TrimSpace(passphrase) == "" {
		return VaultRestoreReport{}, errors.New("vault passphrase is required")
	}
	ctx, done, err := a.beginOperation()
	if err != nil {
		return VaultRestoreReport{}, err
	}
	defer done()
	inspected, err := bundle.Inspect(ctx, dir)
	if err != nil {
		return VaultRestoreReport{}, err
	}
	if !inspected.Manifest.Selection.Sensitive.Included {
		return VaultRestoreReport{}, errors.New("bundle has no encrypted sensitive archive")
	}
	archiveRoot, err := os.OpenRoot(dir)
	if err != nil {
		return VaultRestoreReport{}, err
	}
	defer archiveRoot.Close()
	archive, err := archiveRoot.Open("sensitive.age")
	if err != nil {
		return VaultRestoreReport{}, err
	}
	if err := payload.VerifyReader(ctx, archive, inspected.Manifest.Selection.Sensitive.SHA256, inspected.Manifest.Selection.Sensitive.Size); err != nil {
		_ = archive.Close()
		return VaultRestoreReport{}, err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		_ = archive.Close()
		return VaultRestoreReport{}, err
	}
	entries, unpackErr := vault.Unpack(archive, passphrase)
	closeErr := archive.Close()
	if err := errors.Join(unpackErr, closeErr); err != nil {
		return VaultRestoreReport{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return VaultRestoreReport{}, err
	}
	targetRoot, err := os.OpenRoot(home)
	if err != nil {
		return VaultRestoreReport{}, err
	}
	defer targetRoot.Close()
	report := VaultRestoreReport{Results: make([]VaultFileResult, 0, len(entries))}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if !profile.SafePath(entry.Name) || !filepath.IsLocal(filepath.FromSlash(entry.Name)) {
			return report, errors.New("decrypted vault contained an unsafe destination")
		}
		parent := filepath.Dir(filepath.FromSlash(entry.Name))
		if err := ensureVaultParent(targetRoot, parent); err != nil {
			report.Results = append(report.Results, VaultFileResult{Name: entry.Name, Status: "failed", Message: err.Error()})
			continue
		}
		file, err := targetRoot.OpenFile(filepath.FromSlash(entry.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			report.Results = append(report.Results, VaultFileResult{Name: entry.Name, Status: "skipped", Message: "target file already exists; it was not overwritten"})
			continue
		}
		if err != nil {
			report.Results = append(report.Results, VaultFileResult{Name: entry.Name, Status: "failed", Message: err.Error()})
			continue
		}
		written, writeErr := file.Write(entry.Data)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil || written != len(entry.Data) {
			_ = targetRoot.Remove(filepath.FromSlash(entry.Name))
			report.Results = append(report.Results, VaultFileResult{Name: entry.Name, Status: "failed", Message: "could not write complete vault entry"})
			continue
		}
		report.Results = append(report.Results, VaultFileResult{Name: entry.Name, Status: "completed", Message: "decrypted file restored without overwriting existing data"})
	}
	return report, nil
}

func (a *App) CancelOperation() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.operation != nil {
		a.operation()
	}
}

func (a *App) ValidateDirectory(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("directory is required")
	}
	return filepath.Abs(dir)
}
