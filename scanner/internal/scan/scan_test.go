package scan

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

type cancelRunner struct {
	cancel context.CancelFunc
	calls  int
}

type emptyRunner struct{}

func (emptyRunner) Output(context.Context, string, ...string) ([]byte, error) { return nil, nil }
func (emptyRunner) Run(context.Context, string, ...string) error              { return nil }
func (emptyRunner) RunProcess(context.Context, execx.Process) error           { return nil }

func (r *cancelRunner) Output(context.Context, string, ...string) ([]byte, error) {
	r.calls++
	r.cancel()
	return nil, context.Canceled
}

func TestCollectorReportsPartialCoverageAndProvenance(t *testing.T) {
	result, err := (Collector{Commands: emptyRunner{}}).Scan(context.Background(), engine.ScanRequest{Home: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Coverage) < 5 {
		t.Fatalf("coverage = %+v", result.Coverage)
	}
	categories := map[string]bool{}
	for _, item := range result.Coverage {
		if item.Source != runtime.GOOS || item.Status == "" || item.Reason == "" {
			t.Errorf("incomplete coverage metadata: %+v", item)
		}
		categories[item.Category] = true
	}
	for _, category := range []string{"hardware", "applications", "developer-tools", "repositories", "configuration"} {
		if !categories[category] {
			t.Errorf("missing %s coverage: %+v", category, result.Coverage)
		}
	}
	if runtime.GOOS == "windows" && !categories["wsl"] {
		t.Errorf("missing WSL coverage: %+v", result.Coverage)
	}
}

func (*cancelRunner) Run(context.Context, string, ...string) error { return nil }

func (*cancelRunner) RunProcess(context.Context, execx.Process) error { return nil }

func TestCollectorUsesCommandRunnerAndStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	commands := &cancelRunner{cancel: cancel}
	_, err := (Collector{Commands: commands}).Scan(ctx, engine.ScanRequest{Home: t.TempDir()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("scan error = %v", err)
	}
	if commands.calls != 1 {
		t.Fatalf("commands after cancellation = %d, want 1", commands.calls)
	}
}

func TestKnownAppIDsAcceptsCatalogIdentityAndSourceAliases(t *testing.T) {
	got := knownAppIDs(map[string]bool{"vscode": true, "git.git": true})
	want := []string{"git", "vscode"}
	if !slices.Equal(got, want) {
		t.Fatalf("known app IDs = %v, want %v", got, want)
	}
}
