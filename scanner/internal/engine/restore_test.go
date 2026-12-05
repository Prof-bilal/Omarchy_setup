package engine

import (
	"context"
	"errors"
	"testing"
)

type targetFunc struct {
	id    string
	calls int
}

func (t *targetFunc) ID() string { return t.id }
func (t *targetFunc) Execute(_ context.Context, _ TargetRequest, _ func(ProgressEvent)) error {
	t.calls++
	return nil
}

func TestRestoreServiceValidatesAndDispatches(t *testing.T) {
	target := &targetFunc{id: "omarchy"}
	service := RestoreService{Targets: map[string]TargetAdapter{"omarchy": target}}
	if err := service.Execute(context.Background(), TargetRequest{TargetID: "omarchy", Operation: TargetStage}, nil); err == nil {
		t.Fatal("stage without paths accepted")
	}
	if err := service.Execute(context.Background(), TargetRequest{TargetID: "omarchy", Operation: "shell"}, nil); err == nil {
		t.Fatal("unknown operation accepted")
	}
	if target.calls != 0 {
		t.Fatal("invalid request reached target")
	}
	if err := service.Execute(context.Background(), TargetRequest{TargetID: "omarchy", Operation: TargetRestore}, nil); err != nil {
		t.Fatal(err)
	}
	if target.calls != 1 {
		t.Fatalf("calls = %d", target.calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := service.Execute(ctx, TargetRequest{TargetID: "omarchy", Operation: TargetRestore}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled restore: %v", err)
	}
}
