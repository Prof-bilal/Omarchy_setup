//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/omarchy"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	req, err := parseRequest(args)
	if err != nil {
		return err
	}
	return (engine.RestoreService{Targets: map[string]engine.TargetAdapter{
		"omarchy": omarchy.Adapter{},
	}}).Execute(ctx, req, nil)
}

func parseRequest(args []string) (engine.TargetRequest, error) {
	if len(args) == 3 && args[0] == "stage" {
		return engine.TargetRequest{TargetID: "omarchy", Operation: engine.TargetStage, Source: args[1], Destination: args[2]}, nil
	}
	if len(args) != 1 {
		return engine.TargetRequest{}, errors.New("usage: omarchy-auto-setup phase-a|phase-b|run|status|retry|rollback-theme")
	}
	operations := map[string]engine.TargetOperation{
		"phase-a":        engine.TargetApplyAppearance,
		"phase-b":        engine.TargetOnlineSetup,
		"run":            engine.TargetRestore,
		"status":         engine.TargetStatus,
		"retry":          engine.TargetRetry,
		"rollback-theme": engine.TargetRollbackAppearance,
		"first-login":    engine.TargetFirstLogin,
	}
	operation, ok := operations[args[0]]
	if !ok {
		return engine.TargetRequest{}, errors.New("unknown setup command")
	}
	return engine.TargetRequest{TargetID: "omarchy", Operation: operation}, nil
}
