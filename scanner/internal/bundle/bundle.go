package bundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/filelock"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
)

const Directory = "migration-bundle"

// ExportRequest configures a verified portable bundle export.
type ExportRequest struct {
	OutputDir       string
	SourceRoot      string
	RelPaths        []string
	Policy          selection.Policy
	BaseManifest    manifest.Manifest
	VaultEntries    []vault.Entry
	VaultPassphrase string
	Resume          string
	ExpectedFiles   *selection.Result
}

// ExportResult summarizes a published and verified bundle.
type ExportResult struct {
	Directory string
	Manifest  manifest.Manifest
}

// InspectResult summarizes bundle validation and payload verification.
type InspectResult struct {
	Manifest manifest.Manifest
	Verified bool
}

// Export selects files, streams payloads, seals optional sensitive entries, verifies read-back, and publishes atomically.
func Export(ctx context.Context, req ExportRequest) (_ ExportResult, exportErr error) {
	if strings.TrimSpace(req.OutputDir) == "" {
		return ExportResult{}, errors.New("output directory is required")
	}
	if err := ctx.Err(); err != nil {
		return ExportResult{}, err
	}
	dest := filepath.Join(req.OutputDir, Directory)
	lock, err := os.OpenFile(filepath.Join(req.OutputDir, ".migration-bundle.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return ExportResult{}, err
	}
	defer lock.Close()
	if err := filelock.TryExclusive(lock); err != nil {
		return ExportResult{}, fmt.Errorf("cannot lock export destination: %w", err)
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return ExportResult{}, errors.New("destination bundle already exists or is inaccessible")
	}

	m := req.BaseManifest
	if m.Format == "" {
		m.Format = manifest.Format
	}
	if m.SchemaVersion == 0 {
		m.SchemaVersion = manifest.SchemaVersion
	}
	if m.BundleID == "" {
		id, err := manifest.NewBundleID()
		if err != nil {
			return ExportResult{}, err
		}
		m.BundleID = id
	}
	if m.CreatedAt == "" {
		m.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if m.Integrity.Algorithm == "" {
		m.Integrity.Algorithm = "sha256"
	}

	var selected selection.Result
	if len(req.RelPaths) > 0 {
		selected, err = selection.Build(ctx, req.SourceRoot, req.RelPaths, req.Policy)
		if err != nil {
			return ExportResult{}, err
		}
	}
	if req.ExpectedFiles != nil && (selected.Incomplete || !reflect.DeepEqual(selected, *req.ExpectedFiles)) {
		return ExportResult{}, errors.New("selected files changed after export preflight")
	}
	selDigest := ComputeSelectionDigest(req.SourceRoot, req.RelPaths)
	requestDigest, err := checkpointDigest(req, selected, m)
	if err != nil {
		return ExportResult{}, err
	}
	journal := Journal{
		OperationID:   m.BundleID,
		BundleID:      m.BundleID,
		CreatedAt:     m.CreatedAt,
		SourceDigest:  selDigest,
		RequestDigest: requestDigest,
		Status:        "in_progress",
	}
	var stage string
	if req.Resume == "" {
		stage, err = os.MkdirTemp(req.OutputDir, stagePrefix)
	} else {
		stage, err = resumeStage(req.OutputDir, req.Resume)
	}
	if err != nil {
		return ExportResult{}, err
	}
	defer func() {
		if exportErr != nil {
			exportErr = fmt.Errorf("%w (pending directory %s)", exportErr, filepath.Base(stage))
		}
	}()
	if req.Resume != "" {
		if err := checkStageTree(stage); err != nil {
			return ExportResult{}, err
		}
		journal, err = LoadJournal(stage, selDigest)
		if err != nil {
			return ExportResult{}, err
		}
		if journal.CreatedAt == "" || journal.BundleID == "" ||
			(journal.Status != "in_progress" && journal.Status != "completed") {
			return ExportResult{}, errors.New("invalid pending export journal")
		}
		if journal.RequestDigest != requestDigest {
			return ExportResult{}, errors.New("source inventory or selected files changed since the interrupted export")
		}
		m.BundleID, m.CreatedAt = journal.BundleID, journal.CreatedAt
		journal.Status, journal.ManifestDigest, journal.CompletedIDs = "in_progress", "", nil
	}
	if err := WriteJournal(stage, journal); err != nil {
		return ExportResult{}, err
	}

	if len(req.RelPaths) > 0 {
		m.Omissions = append(m.Omissions, selected.Omissions...)

		srcRoot, err := os.OpenRoot(req.SourceRoot)
		if err != nil {
			return ExportResult{}, err
		}
		defer srcRoot.Close()

		var cache *os.Root
		if req.Resume != "" {
			cache, err = os.OpenRoot(stage)
			if err != nil {
				return ExportResult{}, err
			}
			defer cache.Close()
		}
		for _, c := range selected.Candidates {
			var blob payload.BlobInfo
			if cache != nil {
				blob, err = payload.ResumeFromRoot(ctx, srcRoot, c.RelPath, c.Size, c.ModTime, cache)
			}
			if cache == nil || (blob.SHA256 != "" && errors.Is(err, os.ErrNotExist)) {
				blob, err = payload.WriteFromRoot(ctx, srcRoot, c.RelPath, c.Size, c.ModTime, stage)
			}
			if err != nil {
				if (req.Resume != "" || req.ExpectedFiles != nil) && (errors.Is(err, payload.ErrCloudPlaceholder) || errors.Is(err, payload.ErrChangedDuringRead)) {
					return ExportResult{}, fmt.Errorf("source changed during verified export: %w", err)
				}
				if errors.Is(err, payload.ErrCloudPlaceholder) {
					m.Omissions = append(m.Omissions, manifest.Omission{Category: "files", Reason: "cloud-only"})
					continue
				}
				if errors.Is(err, payload.ErrChangedDuringRead) {
					m.Omissions = append(m.Omissions, manifest.Omission{
						Category: "files",
						Reason:   "changed-during-read",
					})
					continue
				}
				return ExportResult{}, err
			}
			m.Selection.Files = append(m.Selection.Files, manifest.File{
				ID:          c.ID,
				DisplayPath: c.DisplayPath,
				PayloadID:   blob.PayloadID,
				Size:        blob.Size,
				SHA256:      blob.SHA256,
				Sensitivity: "ordinary",
			})
			journal.CompletedIDs = append(journal.CompletedIDs, c.ID)
		}
		if cache != nil {
			_ = cache.Close()
		}
	}

	if req.Resume != "" {
		if err := pruneInterruptedFiles(stage, m.Selection.Files); err != nil {
			return ExportResult{}, err
		}
		for _, name := range []string{"manifest.json", "sensitive.age"} {
			if err := os.Remove(filepath.Join(stage, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return ExportResult{}, err
			}
		}
	}

	if len(req.VaultEntries) > 0 {
		if req.VaultPassphrase == "" {
			return ExportResult{}, errors.New("vault passphrase is required when sensitive entries are included")
		}
		sensPath := filepath.Join(stage, "sensitive.age")
		f, err := os.OpenFile(sensPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return ExportResult{}, err
		}
		packErr := vault.Pack(f, req.VaultPassphrase, req.VaultEntries)
		closeErr := f.Close()
		if packErr != nil {
			return ExportResult{}, packErr
		}
		if closeErr != nil {
			return ExportResult{}, closeErr
		}
		size, sum, err := hashFile(ctx, sensPath)
		if err != nil {
			return ExportResult{}, err
		}
		m.Selection.Sensitive = manifest.SensitivePayload{
			Included:  true,
			PayloadID: "sensitive",
			Size:      size,
			SHA256:    sum,
		}
	}

	if err := ctx.Err(); err != nil {
		return ExportResult{}, err
	}

	// Read-back verification pass before setting Verified=true.
	stageRoot, err := os.OpenRoot(stage)
	if err != nil {
		return ExportResult{}, err
	}
	uniqueBlobs := map[string]int64{}
	for _, f := range m.Selection.Files {
		if prev, ok := uniqueBlobs[f.SHA256]; ok && prev != f.Size {
			_ = stageRoot.Close()
			return ExportResult{}, payload.ErrDigestMismatch
		}
		uniqueBlobs[f.SHA256] = f.Size
	}
	for sum, sz := range uniqueBlobs {
		if err := payload.VerifyBlob(ctx, stageRoot, sum, sz); err != nil {
			_ = stageRoot.Close()
			return ExportResult{}, fmt.Errorf("read-back verification failed: %w", err)
		}
	}
	_ = stageRoot.Close()

	if m.Selection.Sensitive.Included {
		size, sum, err := hashFile(ctx, filepath.Join(stage, "sensitive.age"))
		if err != nil || size != m.Selection.Sensitive.Size || sum != m.Selection.Sensitive.SHA256 {
			return ExportResult{}, payload.ErrDigestMismatch
		}
	}

	m.Integrity.Verified = true
	if err := manifest.Seal(&m); err != nil {
		return ExportResult{}, fmt.Errorf("manifest seal failed: %w", err)
	}

	manifestBytes, err := manifest.Marshal(m)
	if err != nil {
		return ExportResult{}, err
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), manifestBytes, 0600); err != nil {
		return ExportResult{}, err
	}

	journal.Status = "completed"
	journal.ManifestDigest = m.Integrity.ManifestDigest
	journal.StageDir = ""
	if err := WriteJournal(stage, journal); err != nil {
		return ExportResult{}, err
	}

	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return ExportResult{}, errors.New("destination appeared during export or is inaccessible")
	}
	if err := ctx.Err(); err != nil {
		return ExportResult{}, err
	}
	if err := os.Rename(stage, dest); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Directory: dest, Manifest: m}, nil
}

// Inspect parses, validates, and verifies all payloads in a published bundle directory.
func Inspect(ctx context.Context, bundleDir string) (InspectResult, error) {
	if strings.HasPrefix(filepath.Base(filepath.Clean(bundleDir)), stagePrefix) {
		return InspectResult{}, errors.New("pending export has not been published")
	}
	if err := ctx.Err(); err != nil {
		return InspectResult{}, err
	}
	root, err := os.OpenRoot(bundleDir)
	if err != nil {
		return InspectResult{}, err
	}
	defer root.Close()

	mf, err := root.Open("manifest.json")
	if err != nil {
		return InspectResult{}, err
	}
	defer mf.Close()

	data, err := io.ReadAll(io.LimitReader(mf, manifest.MaxManifestBytes+1))
	if err != nil {
		return InspectResult{}, err
	}
	if len(data) > manifest.MaxManifestBytes {
		return InspectResult{}, errors.New("manifest exceeds maximum allowed size")
	}

	m, err := manifest.Parse(data)
	if err != nil {
		return InspectResult{}, err
	}
	if !m.Integrity.Verified {
		return InspectResult{}, errors.New("manifest integrity is not marked verified")
	}
	expectedDigest, err := manifest.Digest(m)
	if err != nil {
		return InspectResult{}, err
	}
	if m.Integrity.ManifestDigest != expectedDigest {
		return InspectResult{}, payload.ErrDigestMismatch
	}
	if f, err := root.Open(JournalFile); err == nil {
		journalData, readErr := io.ReadAll(io.LimitReader(f, manifest.MaxManifestBytes+1))
		_ = f.Close()
		if readErr != nil {
			return InspectResult{}, readErr
		}
		if err := validatePublication(journalData, m); err != nil {
			return InspectResult{}, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return InspectResult{}, err
	}

	uniqueBlobs := map[string]int64{}
	for _, f := range m.Selection.Files {
		uniqueBlobs[f.SHA256] = f.Size
	}
	for sum, sz := range uniqueBlobs {
		if err := payload.VerifyBlob(ctx, root, sum, sz); err != nil {
			return InspectResult{}, err
		}
	}

	if m.Selection.Sensitive.Included {
		sf, err := root.Open("sensitive.age")
		if err != nil {
			return InspectResult{}, err
		}
		verifyErr := payload.VerifyReader(ctx, sf, m.Selection.Sensitive.SHA256, m.Selection.Sensitive.Size)
		_ = sf.Close()
		if verifyErr != nil {
			return InspectResult{}, verifyErr
		}
	}

	return InspectResult{Manifest: m, Verified: true}, nil
}

func hashFile(ctx context.Context, filePath string) (int64, string, error) {
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}
