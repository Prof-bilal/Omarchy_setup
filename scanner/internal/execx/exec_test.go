package execx

import (
	"context"
	"errors"
	"testing"
)

func TestOSRunnerHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (OSRunner{}).Output(ctx, "go", "version"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled process: %v", err)
	}
}

func TestOSRunnerHonorsProcessContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (OSRunner{}).RunProcess(ctx, Process{Name: "go", Args: []string{"version"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled process: %v", err)
	}
}
