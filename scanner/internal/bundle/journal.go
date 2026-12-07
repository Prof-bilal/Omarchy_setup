// Package bundle stages, verifies, publishes, and inspects portable migration bundles.
package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
)

const JournalFile = "operation.json"

// Journal records resumable export state bound to a deterministic source selection digest.
type Journal struct {
	OperationID    string   `json:"operation_id"`
	BundleID       string   `json:"bundle_id"`
	CreatedAt      string   `json:"created_at,omitempty"`
	SourceDigest   string   `json:"source_digest"`
	RequestDigest  string   `json:"request_digest,omitempty"`
	ManifestDigest string   `json:"manifest_digest,omitempty"`
	StageDir       string   `json:"stage_dir"`
	Status         string   `json:"status"` // in_progress | completed | canceled
	UpdatedAt      string   `json:"updated_at"`
	CompletedIDs   []string `json:"completed_ids,omitempty"`
}

// ComputeSelectionDigest produces a stable SHA-256 over the source root and selected relative paths.
func ComputeSelectionDigest(sourceRoot string, relPaths []string) string {
	h := sha256.New()
	_, _ = h.Write([]byte(sourceRoot))
	_, _ = h.Write([]byte{0})
	for _, p := range relPaths {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// WriteJournal atomically writes operation.json inside dir.
func WriteJournal(dir string, j Journal) error {
	j.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".journal-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, filepath.Join(dir, JournalFile))
}

// LoadJournal reads operation.json and validates that it matches expectedSourceDigest.
func LoadJournal(dir string, expectedSourceDigest string) (Journal, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Journal{}, err
	}
	defer root.Close()
	f, err := root.Open(JournalFile)
	if err != nil {
		return Journal{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, manifest.MaxManifestBytes+1))
	if err != nil {
		return Journal{}, err
	}
	if len(data) > manifest.MaxManifestBytes {
		return Journal{}, errors.New("operation journal exceeds maximum allowed size")
	}
	var j Journal
	if err := json.Unmarshal(data, &j); err != nil {
		return Journal{}, err
	}
	if j.SourceDigest != expectedSourceDigest {
		return Journal{}, errors.New("journal source digest mismatch; cannot resume")
	}
	if j.Status == "canceled" {
		return Journal{}, errors.New("operation was canceled and cannot resume")
	}
	return j, nil
}

func validatePublication(data []byte, m manifest.Manifest) error {
	var j Journal
	if len(data) > manifest.MaxManifestBytes || json.Unmarshal(data, &j) != nil ||
		j.Status != "completed" || j.BundleID != m.BundleID ||
		(j.ManifestDigest != "" && j.ManifestDigest != m.Integrity.ManifestDigest) {
		return errors.New("bundle publication journal is incomplete or does not match the manifest")
	}
	return nil
}
