// Package restore implements platform-independent, digest-bound restore planning and orchestration.
package restore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/filelock"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

var (
	ErrStaleDigest    = errors.New("restore state manifest digest does not match bundle")
	ErrTargetMismatch = errors.New("restore plan or state belongs to a different or unverified target destination")
	ErrRestoreBusy    = errors.New("restore state is already in use or cannot be locked")
)

// State persists durable per-action progress bound to a bundle digest and target identity.
type State struct {
	BundleID       string                         `json:"bundle_id"`
	ManifestDigest string                         `json:"manifest_digest"`
	TargetID       string                         `json:"target_id"`
	DestinationID  string                         `json:"destination_id,omitempty"`
	PlanDigest     string                         `json:"plan_digest"`
	UpdatedAt      string                         `json:"updated_at"`
	Completed      map[string]target.ActionResult `json:"completed"`
}

// NewState initializes an empty State bound to manifestDigest and targetID.
func NewState(bundleID, manifestDigest, targetID, destinationID, planDigest string) State {
	return State{
		BundleID:       bundleID,
		ManifestDigest: manifestDigest,
		TargetID:       targetID,
		DestinationID:  destinationID,
		PlanDigest:     planDigest,
		Completed:      map[string]target.ActionResult{},
	}
}

// LoadState reads statePath and verifies it matches expectedDigest and expectedTarget.
func LoadState(statePath, expectedDigest, expectedTarget string) (State, error) {
	root, err := os.OpenRoot(filepath.Dir(statePath))
	if err != nil {
		return State{}, err
	}
	defer root.Close()
	data, err := profile.Read(root, filepath.Base(statePath), 16<<20)
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, err
	}
	if s.ManifestDigest != expectedDigest {
		return State{}, ErrStaleDigest
	}
	if s.TargetID != expectedTarget {
		return State{}, ErrTargetMismatch
	}
	if s.Completed == nil {
		s.Completed = map[string]target.ActionResult{}
	}
	return s, nil
}

func lockState(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if info, err := lock.Stat(); err != nil || !info.Mode().IsRegular() || filelock.TryExclusive(lock) != nil {
		_ = lock.Close()
		return nil, ErrRestoreBusy
	}
	return lock, nil
}

// SaveState atomically writes s to statePath.
func SaveState(statePath string, s State) error {
	s.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(statePath), ".restore-state-*")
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
	return os.Rename(tmpPath, statePath)
}
