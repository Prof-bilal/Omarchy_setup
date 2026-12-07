package restore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

// Plan is a deterministic dry-run restore plan produced before any side effects.
type Plan struct {
	BundleID       string                 `json:"bundle_id"`
	ManifestDigest string                 `json:"manifest_digest"`
	TargetID       string                 `json:"target_id"`
	PlanDigest     string                 `json:"plan_digest"`
	Capabilities   target.Capabilities    `json:"capabilities"`
	Preflight      target.PreflightReport `json:"preflight"`
	Actions        []target.Action        `json:"actions"`
	Choices        target.UserChoices     `json:"choices"`
	Unsupported    []string               `json:"unsupported,omitempty"`
	RollbackNote   string                 `json:"rollback_note"`
}

// BuildPlan inspects bundleDir, runs target preflight, and produces a deterministic dry-run Plan.
func BuildPlan(ctx context.Context, bundleDir string, adapter target.Adapter, choices target.UserChoices) (Plan, error) {
	if err := ctx.Err(); err != nil {
		return Plan{}, err
	}
	if adapter == nil {
		return Plan{}, errors.New("target adapter unavailable")
	}

	inspected, err := bundle.Inspect(ctx, bundleDir)
	if err != nil {
		return Plan{}, err
	}

	preflight, err := adapter.Preflight(ctx, inspected.Manifest)
	if err != nil {
		return Plan{}, err
	}

	actions, unsupported, err := adapter.Plan(ctx, inspected.Manifest, choices)
	if err != nil {
		return Plan{}, err
	}

	caps := adapter.Capabilities()
	rollbackNote := "Rollback is limited to target-supported actions; package and file actions are not transactional."
	if !caps.RollbackSupported {
		rollbackNote = "This target adapter does not support automated rollback; failed or partial actions require manual cleanup."
	}

	return Plan{
		BundleID:       inspected.Manifest.BundleID,
		ManifestDigest: inspected.Manifest.Integrity.ManifestDigest,
		TargetID:       adapter.ID(),
		PlanDigest:     computePlanDigest(adapter.ID(), preflight.DestinationID, inspected.Manifest.Integrity.ManifestDigest, actions, choices),
		Capabilities:   caps,
		Preflight:      preflight,
		Actions:        actions,
		Choices:        choices,
		Unsupported:    unsupported,
		RollbackNote:   rollbackNote,
	}, nil
}

func computePlanDigest(targetID, destinationID, manifestDigest string, actions []target.Action, choices target.UserChoices) string {
	h := sha256.New()
	_, _ = h.Write([]byte(targetID))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(manifestDigest))
	_, _ = h.Write([]byte{0})
	encoder := json.NewEncoder(h)
	_ = encoder.Encode(destinationID)
	_ = encoder.Encode(choices)
	_ = encoder.Encode(actions)
	return hex.EncodeToString(h.Sum(nil))
}
