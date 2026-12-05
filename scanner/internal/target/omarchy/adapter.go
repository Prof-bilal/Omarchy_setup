//go:build linux

package omarchy

import (
	"context"
	"errors"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
)

type Adapter struct{ Interaction engine.Interaction }

func (Adapter) ID() string { return "omarchy" }

func (a Adapter) Execute(ctx context.Context, req engine.TargetRequest, report func(engine.ProgressEvent)) error {
	if req.TargetID != a.ID() {
		return errors.New("target request does not match Omarchy adapter")
	}
	if req.Operation == engine.TargetStage {
		if report != nil {
			report(engine.ProgressEvent{Phase: "stage", Status: "running", At: time.Now().UTC()})
		}
		err := StageContext(ctx, req.Source, req.Destination)
		status := "completed"
		if err != nil {
			status = "failed"
		}
		if report != nil {
			report(engine.ProgressEvent{Phase: "stage", Status: status, At: time.Now().UTC()})
		}
		return err
	}
	operation := map[engine.TargetOperation]string{
		engine.TargetApplyAppearance:    "phase-a",
		engine.TargetOnlineSetup:        "phase-b",
		engine.TargetRestore:            "run",
		engine.TargetFirstLogin:         "first-login",
		engine.TargetStatus:             "status",
		engine.TargetRetry:              "retry",
		engine.TargetRollbackAppearance: "rollback-theme",
	}[req.Operation]
	if operation == "" {
		return errors.New("unsupported Omarchy operation")
	}
	return RunWithInteraction(ctx, []string{operation}, report, a.Interaction)
}
