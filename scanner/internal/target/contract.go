// Package target defines platform-independent restore target contracts and capabilities.
package target

import (
	"context"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
)

// ActionKind classifies a typed, non-executable restore operation.
type ActionKind string

const (
	KindPackage    ActionKind = "package"
	KindRuntime    ActionKind = "runtime"
	KindFile       ActionKind = "file"
	KindSetting    ActionKind = "setting"
	KindRepository ActionKind = "repository"
	KindManual     ActionKind = "manual"
)

// Capabilities declares what a target adapter supports and requires.
type Capabilities struct {
	SupportsPackages  bool `json:"supports_packages"`
	SupportsRuntimes  bool `json:"supports_runtimes"`
	SupportsFiles     bool `json:"supports_files"`
	SupportsSettings  bool `json:"supports_settings"`
	RequiresNetwork   bool `json:"requires_network"`
	RequiresPrivilege bool `json:"requires_privilege"`
	RollbackSupported bool `json:"rollback_supported"`
}

// UserChoices captures explicit user approvals for restore planning.
type UserChoices struct {
	OverwriteFiles bool              `json:"overwrite_files"`
	SkipPackages   bool              `json:"skip_packages"`
	SkipFiles      bool              `json:"skip_files"`
	Overrides      map[string]string `json:"overrides,omitempty"`
}

// Action is a deterministic, typed restore step with no shell fragments.
type Action struct {
	ID           string     `json:"id"`
	Kind         ActionKind `json:"kind"`
	Title        string     `json:"title"`
	TargetRef    string     `json:"target_ref"`
	Idempotent   bool       `json:"idempotent"`
	RequiresNet  bool       `json:"requires_net"`
	RequiresRoot bool       `json:"requires_root"`
	Rollbackable bool       `json:"rollbackable"`
}

// ActionResult records the outcome of applying one Action.
type ActionResult struct {
	ActionID     string `json:"action_id"`
	Status       string `json:"status"` // completed | skipped | failed | manual
	Message      string `json:"message,omitempty"`
	Rollbackable bool   `json:"rollbackable"`
}

// PreflightReport summarizes target readiness before planning or execution.
type PreflightReport struct {
	TargetID         string   `json:"target_id"`
	DestinationID    string   `json:"destination_id,omitempty"`
	Online           bool     `json:"online"`
	Privileged       bool     `json:"privileged"`
	Warnings         []string `json:"warnings,omitempty"`
	Blockers         []string `json:"blockers,omitempty"`
	NetworkUnchecked bool     `json:"network_unchecked,omitempty"`
}

// Adapter is implemented by each supported target OS/distro (Omarchy, Ubuntu, Fedora, etc.).
type Adapter interface {
	ID() string
	Capabilities() Capabilities
	Preflight(ctx context.Context, m manifest.Manifest) (PreflightReport, error)
	Plan(ctx context.Context, m manifest.Manifest, choices UserChoices) ([]Action, []string, error)
	Apply(ctx context.Context, bundleDir string, m manifest.Manifest, action Action) (ActionResult, error)
}
