package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
)

const stagePrefix = ".migration-bundle-"

func checkpointDigest(req ExportRequest, selected selection.Result, m manifest.Manifest) (string, error) {
	m.BundleID, m.CreatedAt = "", ""
	digest, err := manifest.Digest(m)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if err := json.NewEncoder(h).Encode([]any{
		ComputeSelectionDigest(req.SourceRoot, req.RelPaths), selected, digest, len(req.VaultEntries) > 0,
	}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func resumeStage(out, name string) (string, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name ||
		!strings.HasPrefix(name, stagePrefix) || len(name) == len(stagePrefix) {
		return "", errors.New("resume requires the pending export directory name within --out")
	}
	stage := filepath.Join(out, name)
	info, err := os.Lstat(stage)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("pending export must be a regular directory")
	}
	return stage, nil
}

func checkStageTree(stage string) error {
	return filepath.WalkDir(stage, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return errors.New("pending export contains a symlink or special file")
		}
		if filepath.Dir(name) == stage {
			switch entry.Name() {
			case "payload":
				if entry.IsDir() {
					return nil
				}
			case JournalFile, "manifest.json", "sensitive.age":
				if !entry.IsDir() {
					return nil
				}
			default:
				if !entry.IsDir() && pendingTemp(entry.Name(), ".journal-") {
					return nil
				}
			}
			return errors.New("unexpected entry in pending export")
		}
		if filepath.Dir(name) == filepath.Join(stage, "payload") && (entry.Name() != "sha256" || !entry.IsDir()) {
			return errors.New("unexpected entry in pending payload store")
		}
		return nil
	})
}

func pendingTemp(name, prefix string) bool {
	suffix, ok := strings.CutPrefix(name, prefix)
	return ok && suffix != "" && strings.Trim(suffix, "0123456789") == ""
}

func pruneInterruptedFiles(stage string, files []manifest.File) error {
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if pendingTemp(entry.Name(), ".journal-") {
			if err := os.Remove(filepath.Join(stage, entry.Name())); err != nil {
				return err
			}
		}
	}
	keep := make(map[string]bool, len(files))
	for _, file := range files {
		path, err := payload.RelBlobPath(file.SHA256)
		if err != nil {
			return err
		}
		keep[filepath.FromSlash(path)] = true
	}
	dir := filepath.Join(stage, "payload", "sha256")
	return filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if name == dir && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(stage, name)
		if err != nil {
			return err
		}
		blob, blobErr := payload.RelBlobPath(entry.Name())
		if (blobErr == nil && filepath.FromSlash(blob) == rel && !keep[rel]) ||
			(filepath.Dir(name) == dir && pendingTemp(entry.Name(), ".blob-")) {
			return os.Remove(name)
		}
		if !keep[rel] {
			return errors.New("unexpected file in pending payload store")
		}
		return nil
	})
}
