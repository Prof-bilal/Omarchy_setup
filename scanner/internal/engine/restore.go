package engine

import (
	"context"
	"errors"
	"fmt"
)

type TargetOperation string

const (
	TargetStage              TargetOperation = "stage"
	TargetApplyAppearance    TargetOperation = "apply-appearance"
	TargetOnlineSetup        TargetOperation = "online-setup"
	TargetRestore            TargetOperation = "restore"
	TargetFirstLogin         TargetOperation = "first-login"
	TargetStatus             TargetOperation = "status"
	TargetRetry              TargetOperation = "retry"
	TargetRollbackAppearance TargetOperation = "rollback-appearance"
)

type TargetRequest struct {
	TargetID    string
	Operation   TargetOperation
	Source      string
	Destination string
}

// Interaction lets a caller handle decisions and secrets without a terminal.
type Interaction interface {
	Confirm(context.Context, string) (bool, error)
	Secret(context.Context, string) (string, error)
}

type TargetAdapter interface {
	ID() string
	Execute(context.Context, TargetRequest, func(ProgressEvent)) error
}

type RestoreService struct {
	Targets map[string]TargetAdapter
}

func (s RestoreService) Execute(ctx context.Context, req TargetRequest, report func(ProgressEvent)) error {
	if err := validateTargetRequest(req); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target := s.Targets[req.TargetID]
	if target == nil || target.ID() != req.TargetID {
		return fmt.Errorf("target adapter unavailable: %s", req.TargetID)
	}
	if err := target.Execute(ctx, req, report); err != nil {
		return err
	}
	return ctx.Err()
}

func validateTargetRequest(req TargetRequest) error {
	if req.TargetID == "" {
		return errors.New("target ID is required")
	}
	if req.Operation == TargetStage {
		if req.Source == "" || req.Destination == "" {
			return errors.New("stage source and destination are required")
		}
		return nil
	}
	if req.Source != "" || req.Destination != "" {
		return errors.New("paths are only valid for stage")
	}
	switch req.Operation {
	case TargetApplyAppearance, TargetOnlineSetup, TargetRestore, TargetFirstLogin, TargetStatus, TargetRetry, TargetRollbackAppearance:
		return nil
	default:
		return errors.New("unsupported target operation")
	}
}
