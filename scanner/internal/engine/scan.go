package engine

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

type ScanRequest struct {
	Home string
}

type Diagnostic struct {
	Severity string
	Category string
	Message  string
}

type Coverage struct {
	Category string
	Source   string
	Status   string
	Reason   string
}

type ProgressEvent struct {
	Phase   string
	Status  string
	Message string
	At      time.Time
}

// Inventory is the current scanner contract. The profile fields remain legacy v1
// until the portable manifest is introduced in Phase 2.
type Inventory struct {
	DetectedApps  []apps.Detected
	SourceVersion string
	ThemeName     string
	Setup         profile.Setup
	Style         profile.Style
	Wallpaper     string
	Homes         []string
	Notes         []string
	Diagnostics   []Diagnostic
	Coverage      []Coverage
}

type Scanner interface {
	Scan(context.Context, ScanRequest) (Inventory, error)
}

type ScanService struct {
	Scanner Scanner
}

func (s ScanService) Scan(ctx context.Context, req ScanRequest, report func(ProgressEvent)) (Inventory, error) {
	if strings.TrimSpace(req.Home) == "" {
		return Inventory{}, errors.New("scan home is required")
	}
	if s.Scanner == nil {
		return Inventory{}, errors.New("source scanner is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return Inventory{}, err
	}
	if report != nil {
		report(ProgressEvent{Phase: "scan", Status: "running", At: time.Now().UTC()})
	}
	result, err := s.Scanner.Scan(ctx, req)
	if err != nil {
		if report != nil {
			status := "failed"
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				status = "canceled"
			}
			report(ProgressEvent{Phase: "scan", Status: status, At: time.Now().UTC()})
		}
		return result, err
	}
	err = ctx.Err()
	if report != nil {
		status := "completed"
		if err != nil {
			status = "canceled"
		}
		report(ProgressEvent{Phase: "scan", Status: status, At: time.Now().UTC()})
	}
	return result, err
}
