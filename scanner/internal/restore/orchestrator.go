package restore

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

var (
	ErrApprovalRequired = errors.New("explicit user approval is required before restore")
	ErrNetworkRequired  = errors.New("action requires network connectivity while target is offline")
	ErrPrivilegeDenied  = errors.New("action requires elevated privileges")
	ErrPlanMismatch     = errors.New("restore plan differs from the approved or recorded plan")
)

// Event reports progress for each restore action.
type Event struct {
	ActionID string `json:"action_id"`
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
}

// Report summarizes an executed or resumed restore run without exposing secrets.
type Report struct {
	BundleID       string                `json:"bundle_id"`
	ManifestDigest string                `json:"manifest_digest"`
	TargetID       string                `json:"target_id"`
	Completed      int                   `json:"completed"`
	Skipped        int                   `json:"skipped"`
	Failed         int                   `json:"failed"`
	Results        []target.ActionResult `json:"results"`
	RollbackNote   string                `json:"rollback_note"`
}

// Execute verifies the bundle, loads/validates durable state, and applies approved actions.
func Execute(ctx context.Context, bundleDir string, adapter target.Adapter, plan Plan, statePath string, approved bool, report func(Event)) (Report, error) {
	if !approved {
		return Report{}, ErrApprovalRequired
	}
	if adapter == nil || adapter.ID() != plan.TargetID {
		return Report{}, errors.New("target adapter unavailable or mismatched")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}

	inspected, err := bundle.Inspect(ctx, bundleDir)
	if err != nil {
		return Report{}, err
	}
	if inspected.Manifest.Integrity.ManifestDigest != plan.ManifestDigest {
		return Report{}, ErrStaleDigest
	}
	if plan.BundleID != inspected.Manifest.BundleID ||
		plan.PlanDigest != computePlanDigest(plan.TargetID, plan.Preflight.DestinationID, plan.ManifestDigest, plan.Actions, plan.Choices) {
		return Report{}, ErrPlanMismatch
	}
	preflight, err := adapter.Preflight(ctx, inspected.Manifest)
	if err != nil {
		return Report{}, err
	}
	if len(preflight.Blockers) != 0 {
		return Report{}, errors.New(strings.Join(preflight.Blockers, "\n"))
	}
	if preflight.DestinationID != plan.Preflight.DestinationID {
		return Report{}, ErrTargetMismatch
	}
	actions, _, err := adapter.Plan(ctx, inspected.Manifest, plan.Choices)
	if err != nil {
		return Report{}, err
	}
	if plan.PlanDigest != computePlanDigest(plan.TargetID, preflight.DestinationID, plan.ManifestDigest, actions, plan.Choices) {
		return Report{}, ErrPlanMismatch
	}

	state := NewState(plan.BundleID, plan.ManifestDigest, plan.TargetID, preflight.DestinationID, plan.PlanDigest)
	if statePath != "" {
		lock, err := lockState(statePath)
		if err != nil {
			return Report{}, err
		}
		defer lock.Close()
		loaded, loadErr := LoadState(statePath, plan.ManifestDigest, plan.TargetID)
		if loadErr == nil {
			if loaded.DestinationID != preflight.DestinationID {
				return Report{}, ErrTargetMismatch
			}
			if loaded.BundleID != plan.BundleID || loaded.PlanDigest != plan.PlanDigest {
				return Report{}, ErrPlanMismatch
			}
			state = loaded
		} else if !errors.Is(loadErr, os.ErrNotExist) {
			return Report{}, loadErr
		}
	}

	out := Report{
		BundleID:       plan.BundleID,
		ManifestDigest: plan.ManifestDigest,
		TargetID:       plan.TargetID,
		Results:        make([]target.ActionResult, 0, len(plan.Actions)),
		RollbackNote:   plan.RollbackNote,
	}

	for _, action := range plan.Actions {
		if err := ctx.Err(); err != nil {
			return out, err
		}

		if prev, ok := state.Completed[action.ID]; ok && prev.Status == "completed" {
			res := target.ActionResult{
				ActionID:     action.ID,
				Status:       "skipped",
				Message:      "already completed",
				Rollbackable: prev.Rollbackable,
			}
			out.Skipped++
			out.Results = append(out.Results, res)
			if report != nil {
				report(Event{ActionID: action.ID, Status: "skipped", Message: res.Message})
			}
			continue
		}

		if action.RequiresNet && !preflight.Online && !preflight.NetworkUnchecked {
			res := target.ActionResult{
				ActionID: action.ID,
				Status:   "failed",
				Message:  redactError(ErrNetworkRequired),
			}
			out.Failed++
			out.Results = append(out.Results, res)
			state.Completed[action.ID] = res
			if statePath != "" {
				_ = SaveState(statePath, state)
			}
			return out, ErrNetworkRequired
		}
		if action.RequiresRoot && !preflight.Privileged {
			res := target.ActionResult{
				ActionID: action.ID,
				Status:   "failed",
				Message:  redactError(ErrPrivilegeDenied),
			}
			out.Failed++
			out.Results = append(out.Results, res)
			state.Completed[action.ID] = res
			if statePath != "" {
				_ = SaveState(statePath, state)
			}
			return out, ErrPrivilegeDenied
		}

		if !action.Idempotent && statePath != "" {
			if prev, ok := state.Completed[action.ID]; ok && prev.Status == "started" {
				return out, errors.New("non-idempotent action has an uncertain outcome; manual recovery is required")
			}
			state.Completed[action.ID] = target.ActionResult{ActionID: action.ID, Status: "started"}
			if err := SaveState(statePath, state); err != nil {
				return out, err
			}
		}
		res, applyErr := adapter.Apply(ctx, bundleDir, inspected.Manifest, action)
		if res.ActionID == "" {
			res.ActionID = action.ID
		}
		if applyErr != nil {
			res.Status = "failed"
			res.Message = redactError(applyErr)
			out.Failed++
			out.Results = append(out.Results, res)
			if action.Idempotent {
				state.Completed[action.ID] = res
				if statePath != "" {
					if err := SaveState(statePath, state); err != nil {
						return out, errors.Join(applyErr, err)
					}
				}
			}
			return out, applyErr
		}

		if res.Status == "" {
			res.Status = "completed"
		}
		res.Message = redactMessage(res.Message)
		if res.Status == "completed" {
			out.Completed++
		} else if res.Status == "skipped" {
			out.Skipped++
		}
		out.Results = append(out.Results, res)
		state.Completed[action.ID] = res
		if statePath != "" {
			if saveErr := SaveState(statePath, state); saveErr != nil {
				return out, saveErr
			}
		}
		if report != nil {
			report(Event{ActionID: action.ID, Status: res.Status, Message: res.Message})
		}
	}

	return out, nil
}

func redactError(err error) string {
	if err == nil {
		return ""
	}
	return redactMessage(err.Error())
}

func redactMessage(msg string) string {
	for _, marker := range []string{"passphrase=", "token=", "secret=", "password="} {
		if idx := strings.Index(strings.ToLower(msg), marker); idx >= 0 {
			return msg[:idx] + marker + "[REDACTED]"
		}
	}
	return msg
}
