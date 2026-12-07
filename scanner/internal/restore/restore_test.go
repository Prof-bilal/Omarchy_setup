package restore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

type fakeAdapter struct {
	id            string
	destination   string
	online        bool
	privileged    bool
	applied       []string
	failOnID      string
	failErr       error
	resultMessage string
	cancelFunc    context.CancelFunc
	cancelAtID    string
	nonIdempotent bool
}

func (f *fakeAdapter) ID() string { return f.id }

func (f *fakeAdapter) Capabilities() target.Capabilities {
	return target.Capabilities{
		SupportsPackages:  true,
		SupportsFiles:     true,
		RequiresNetwork:   true,
		RollbackSupported: false,
	}
}

func (f *fakeAdapter) Preflight(ctx context.Context, m manifest.Manifest) (target.PreflightReport, error) {
	return target.PreflightReport{
		TargetID:      f.id,
		DestinationID: f.destination,
		Online:        f.online,
		Privileged:    f.privileged,
	}, nil
}

func TestExecuteBindsStateToDestinationAndLocksConcurrentRestore(t *testing.T) {
	ctx := context.Background()
	bundleDir := makeTestBundle(t)
	a := &fakeAdapter{id: "fake-target", destination: "home-a", online: true, privileged: true}
	plan, err := BuildPlan(ctx, bundleDir, a, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "restore.json")
	lock, err := lockState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err := Execute(ctx, bundleDir, a, plan, statePath, true, nil); !errors.Is(err, ErrRestoreBusy) || len(a.applied) != 0 {
		t.Fatalf("concurrent restore returned %v with applied actions %v", err, a.applied)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(ctx, bundleDir, a, plan, statePath, true, nil); err != nil {
		t.Fatal(err)
	}
	a.applied = nil
	a.destination = "home-b"
	if _, err := Execute(ctx, bundleDir, a, plan, statePath, true, nil); !errors.Is(err, ErrTargetMismatch) {
		t.Fatalf("using the original plan for another home returned %v", err)
	}
	plan, err = BuildPlan(ctx, bundleDir, a, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(ctx, bundleDir, a, plan, statePath, true, nil); !errors.Is(err, ErrTargetMismatch) {
		t.Fatalf("using the old state with a new plan returned %v", err)
	}
	if len(a.applied) != 0 {
		t.Fatalf("a mismatch still applied actions: %v", a.applied)
	}
}

func (f *fakeAdapter) Plan(ctx context.Context, m manifest.Manifest, choices target.UserChoices) ([]target.Action, []string, error) {
	actions := []target.Action{
		{ID: "act:1", Kind: target.KindFile, Title: "Restore file", TargetRef: "docs/readme.md", Idempotent: !f.nonIdempotent},
		{ID: "act:2", Kind: target.KindPackage, Title: "Install pkg", TargetRef: "git", Idempotent: true, RequiresNet: true, RequiresRoot: true},
	}
	return actions, []string{"unsupported:custom-tool"}, nil
}

func (f *fakeAdapter) Apply(ctx context.Context, bundleDir string, m manifest.Manifest, action target.Action) (target.ActionResult, error) {
	if f.cancelAtID == action.ID && f.cancelFunc != nil {
		f.cancelFunc()
	}
	if f.failOnID == action.ID {
		return target.ActionResult{ActionID: action.ID, Status: "failed"}, f.failErr
	}
	f.applied = append(f.applied, action.ID)
	return target.ActionResult{ActionID: action.ID, Status: "completed", Message: f.resultMessage}, nil
}

func makeTestBundle(t *testing.T) string {
	t.Helper()
	srcDir := t.TempDir()
	outDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(srcDir, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "docs", "readme.md"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	m := manifest.Manifest{
		Format:        manifest.Format,
		SchemaVersion: manifest.SchemaVersion,
		Source: manifest.Source{
			OS:             "linux",
			OSVersion:      "Arch",
			ScannerVersion: "test-1.0",
			Scopes:         []string{"local"},
		},
		Inventory: manifest.Inventory{
			Hardware:       []manifest.HardwareFact{},
			Applications:   []manifest.Application{},
			DeveloperTools: []manifest.DeveloperTool{},
			Repositories:   []manifest.Repository{},
			Settings:       []manifest.Setting{},
		},
		Coverage: []manifest.Coverage{
			{Category: "hardware", Source: "local", Status: "complete", Reason: "none"},
			{Category: "applications", Source: "local", Status: "complete", Reason: "none"},
			{Category: "developer-tools", Source: "local", Status: "complete", Reason: "none"},
			{Category: "repositories", Source: "local", Status: "complete", Reason: "none"},
			{Category: "files", Source: "local", Status: "complete", Reason: "none"},
			{Category: "settings", Source: "local", Status: "complete", Reason: "none"},
			{Category: "sensitive", Source: "local", Status: "complete", Reason: "none"},
		},
		Selection: manifest.Selection{
			Applications:   []string{},
			DeveloperTools: []string{},
			Repositories:   []string{},
			Files:          []manifest.File{},
			Settings:       []string{},
		},
		Omissions: []manifest.Omission{},
		Integrity: manifest.Integrity{Algorithm: "sha256"},
	}
	res, err := bundle.Export(context.Background(), bundle.ExportRequest{
		OutputDir:    outDir,
		SourceRoot:   srcDir,
		RelPaths:     []string{"docs/readme.md"},
		Policy:       selection.DefaultPolicy(),
		BaseManifest: m,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Directory
}

func TestExecuteRejectsChangedActionsAndRecordedChoices(t *testing.T) {
	ctx := context.Background()
	bundleDir := makeTestBundle(t)
	adapter := &fakeAdapter{id: "fake-target", online: true, privileged: true}
	plan, err := BuildPlan(ctx, bundleDir, adapter, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "state.json")
	if _, err := Execute(ctx, bundleDir, adapter, plan, statePath, true, nil); err != nil {
		t.Fatal(err)
	}
	adapter.applied = nil
	plan.Actions[0].RequiresRoot = true
	if _, err := Execute(ctx, bundleDir, adapter, plan, statePath, true, nil); !errors.Is(err, ErrPlanMismatch) {
		t.Fatalf("changed action returned %v", err)
	}
	plan.PlanDigest = computePlanDigest(plan.TargetID, plan.Preflight.DestinationID, plan.ManifestDigest, plan.Actions, plan.Choices)
	if _, err := Execute(ctx, bundleDir, adapter, plan, "", true, nil); !errors.Is(err, ErrPlanMismatch) {
		t.Fatalf("self-consistent plan with unapproved action returned %v", err)
	}
	plan, err = BuildPlan(ctx, bundleDir, adapter, target.UserChoices{OverwriteFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(ctx, bundleDir, adapter, plan, statePath, true, nil); !errors.Is(err, ErrPlanMismatch) {
		t.Fatalf("changed restore policy returned %v", err)
	}
	if len(adapter.applied) != 0 {
		t.Fatalf("applied actions despite mismatch: %v", adapter.applied)
	}
}

func TestExecuteDoesNotRetryUncertainNonIdempotentAction(t *testing.T) {
	ctx := context.Background()
	bundleDir := makeTestBundle(t)
	interrupted := errors.New("interrupted during action")
	adapter := &fakeAdapter{
		id: "fake-target", online: true, privileged: true, nonIdempotent: true,
		failOnID: "act:1", failErr: interrupted,
	}
	plan, err := BuildPlan(ctx, bundleDir, adapter, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "state.json")
	if _, err := Execute(ctx, bundleDir, adapter, plan, statePath, true, nil); !errors.Is(err, interrupted) {
		t.Fatalf("first execution returned %v", err)
	}
	adapter.failOnID = ""
	if _, err := Execute(ctx, bundleDir, adapter, plan, statePath, true, nil); err == nil || len(adapter.applied) != 0 {
		t.Fatalf("retried uncertain action: err=%v applied=%v", err, adapter.applied)
	}
}

func TestExecuteRedactsAdapterResultMessages(t *testing.T) {
	bundleDir := makeTestBundle(t)
	adapter := &fakeAdapter{
		id: "fake-target", online: true, privileged: true,
		resultMessage: "installed token=supersecret",
	}
	plan, err := BuildPlan(context.Background(), bundleDir, adapter, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	report, err := Execute(context.Background(), bundleDir, adapter, plan, "", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := report.Results[0].Message; got != "installed token=[REDACTED]" {
		t.Fatalf("adapter result leaked secret: %q", got)
	}
}

func TestPlanDeterminismAndInvalidBundleRejection(t *testing.T) {
	bundleDir := makeTestBundle(t)
	adapter := &fakeAdapter{id: "fake-target", online: true, privileged: true}

	p1, err := BuildPlan(context.Background(), bundleDir, adapter, target.UserChoices{})
	if err != nil {
		t.Fatalf("BuildPlan failed: %v", err)
	}
	p2, err := BuildPlan(context.Background(), bundleDir, adapter, target.UserChoices{})
	if err != nil {
		t.Fatalf("BuildPlan 2 failed: %v", err)
	}
	if p1.PlanDigest != p2.PlanDigest {
		t.Fatalf("non-deterministic plan digest: %s != %s", p1.PlanDigest, p2.PlanDigest)
	}

	// Unapproved execution must fail before side effects.
	if _, err := Execute(context.Background(), bundleDir, adapter, p1, "", false, nil); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("expected ErrApprovalRequired, got %v", err)
	}
	if len(adapter.applied) != 0 {
		t.Fatalf("expected 0 applied actions, got %d", len(adapter.applied))
	}

	// Tampered bundle must be rejected before planning.
	if err := os.WriteFile(filepath.Join(bundleDir, "manifest.json"), []byte("{bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildPlan(context.Background(), bundleDir, adapter, target.UserChoices{}); err == nil {
		t.Fatal("expected invalid bundle to fail BuildPlan")
	}
}

func TestResumeSkipsCompletedAndRejectsStaleDigest(t *testing.T) {
	bundleDir := makeTestBundle(t)
	statePath := filepath.Join(t.TempDir(), "restore-state.json")

	// First run: offline blocks act:2 after act:1 succeeds.
	offlineAdapter := &fakeAdapter{id: "fake-target", online: false, privileged: true}
	planOffline, err := BuildPlan(context.Background(), bundleDir, offlineAdapter, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), bundleDir, offlineAdapter, planOffline, statePath, true, nil); !errors.Is(err, ErrNetworkRequired) {
		t.Fatalf("expected ErrNetworkRequired, got %v", err)
	}
	if len(offlineAdapter.applied) != 1 || offlineAdapter.applied[0] != "act:1" {
		t.Fatalf("expected act:1 applied, got %+v", offlineAdapter.applied)
	}

	// Second run (resume online): act:1 must be skipped, act:2 must run.
	onlineAdapter := &fakeAdapter{id: "fake-target", online: true, privileged: true}
	planOnline, err := BuildPlan(context.Background(), bundleDir, onlineAdapter, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Execute(context.Background(), bundleDir, onlineAdapter, planOnline, statePath, true, nil)
	if err != nil {
		t.Fatalf("resume Execute failed: %v", err)
	}
	if rep.Skipped != 1 || rep.Completed != 1 || len(onlineAdapter.applied) != 1 || onlineAdapter.applied[0] != "act:2" {
		t.Fatalf("unexpected resume report: %+v, applied=%+v", rep, onlineAdapter.applied)
	}

	// Stale digest or target mismatch must fail.
	if _, err := LoadState(statePath, "0000", "fake-target"); !errors.Is(err, ErrStaleDigest) {
		t.Fatalf("expected ErrStaleDigest, got %v", err)
	}
	if _, err := LoadState(statePath, planOnline.ManifestDigest, "other-target"); !errors.Is(err, ErrTargetMismatch) {
		t.Fatalf("expected ErrTargetMismatch, got %v", err)
	}
}

func TestCancelBetweenActionsAndSecretRedaction(t *testing.T) {
	bundleDir := makeTestBundle(t)
	ctx, cancel := context.WithCancel(context.Background())
	adapter := &fakeAdapter{
		id:         "fake-target",
		online:     true,
		privileged: true,
		cancelFunc: cancel,
		cancelAtID: "act:1",
	}
	plan, err := BuildPlan(context.Background(), bundleDir, adapter, target.UserChoices{})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Execute(ctx, bundleDir, adapter, plan, "", true, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if len(adapter.applied) != 1 || rep.Completed != 1 {
		t.Fatalf("expected only act:1 before cancel, got applied=%+v rep=%+v", adapter.applied, rep)
	}

	// Verify secret redaction in error messages.
	adapterFail := &fakeAdapter{
		id:         "fake-target",
		online:     true,
		privileged: true,
		failOnID:   "act:1",
		failErr:    errors.New("auth failed passphrase=supersecret"),
	}
	repFail, err := Execute(context.Background(), bundleDir, adapterFail, plan, "", true, nil)
	if err == nil || len(repFail.Results) != 1 {
		t.Fatalf("expected failure result, got err=%v rep=%+v", err, repFail)
	}
	if repFail.Results[0].Message != "auth failed passphrase=[REDACTED]" {
		t.Fatalf("expected redacted message, got %q", repFail.Results[0].Message)
	}
}
