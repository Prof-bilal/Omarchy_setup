//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/bundle"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/gunner"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/restore"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/fedora"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/omarchy"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/ubuntu"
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
	if len(args) == 4 && args[0] == "stage-bundle" {
		return bundle.Stage(ctx, args[1], args[2], args[3])
	}
	if len(args) == 2 && args[0] == "verify-install-bundle" {
		return verifyInstallBundle(ctx, execx.OSRunner{}, args[1])
	}
	if len(args) > 0 && args[0] == "restore-bundle" {
		return runRestoreBundle(ctx, args[1:])
	}
	req, err := parseRequest(args)
	if err != nil {
		return err
	}
	return (engine.RestoreService{Targets: map[string]engine.TargetAdapter{
		"omarchy": omarchy.Adapter{},
	}}).Execute(ctx, req, nil)
}

func verifyInstallBundle(ctx context.Context, commands execx.Runner, cidata string) error {
	root, err := os.OpenRoot(cidata)
	if err != nil {
		return err
	}
	defer root.Close()
	data, err := profile.Read(root, gunner.ConfigFile, 1<<20)
	if err != nil {
		return err
	}
	var cfg struct {
		Install struct {
			ManifestDigest *string `json:"migration_manifest_digest"`
		} `json:"omarchy_install"`
		Disk struct {
			Devices []struct {
				Device string `json:"device"`
				Wipe   bool   `json:"wipe"`
			} `json:"device_modifications"`
		} `json:"disk_config"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if cfg.Install.ManifestDigest == nil {
		return nil
	}
	if _, err := root.Lstat("defer-provisioning"); !errors.Is(err, os.ErrNotExist) {
		return errors.New("portable installer handoff requires an explicit target account")
	}
	info, err := root.Lstat(bundle.Directory)
	if err != nil || !info.IsDir() {
		return errors.New("single-boot migration bundle is missing")
	}
	res, err := bundle.Inspect(ctx, filepath.Join(cidata, bundle.Directory))
	if err != nil {
		return err
	}
	if res.Manifest.Integrity.ManifestDigest != *cfg.Install.ManifestDigest {
		return errors.New("single-boot configuration does not match the verified migration bundle")
	}
	if len(cfg.Disk.Devices) != 1 || !cfg.Disk.Devices[0].Wipe {
		return errors.New("single-boot configuration requires exactly one wipe target")
	}
	return gunner.VerifyInstallDisks(ctx, commands, cidata, cfg.Disk.Devices[0].Device)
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

func runRestoreBundle(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("restore-bundle", flag.ContinueOnError)
	targetID := fs.String("target", "omarchy", "target distro adapter (omarchy, ubuntu, fedora)")
	targetHome := fs.String("target-home", "", "destination home directory (defaults to current user home)")
	dryRun := fs.Bool("dry-run", false, "plan and print actions without applying changes")
	yes := fs.Bool("yes", false, "approve execution of the restore plan")
	overwrite := fs.Bool("overwrite", false, "overwrite existing destination files")
	skipPackages := fs.Bool("skip-packages", false, "omit package installations from the plan")
	skipFiles := fs.Bool("skip-files", false, "omit file restoration from the plan")
	stateFile := fs.String("state", "", "path to durable restore-state.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: omarchy-auto-setup restore-bundle [options] <bundle-dir>")
	}
	bundleDir := fs.Arg(0)
	home := *targetHome
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return err
		}
	}
	if *stateFile == "" {
		*stateFile = filepath.Join(home, ".local", "state", "omarchy-setup", "restore-state.json")
	}
	runner := execx.OSRunner{Timeout: 5 * time.Minute}
	var adapter target.Adapter
	switch *targetID {
	case "omarchy":
		adapter = omarchy.BundleAdapter{Runner: runner, TargetHome: home, OverwriteFiles: *overwrite, DryRun: *dryRun}
	case "ubuntu":
		adapter = ubuntu.Adapter{Runner: runner, TargetHome: home, OverwriteFiles: *overwrite, DryRun: *dryRun}
	case "fedora":
		adapter = fedora.Adapter{Runner: runner, TargetHome: home, OverwriteFiles: *overwrite, DryRun: *dryRun}
	default:
		return fmt.Errorf("unsupported target adapter: %s", *targetID)
	}
	plan, err := restore.BuildPlan(ctx, bundleDir, adapter, target.UserChoices{
		OverwriteFiles: *overwrite, SkipPackages: *skipPackages, SkipFiles: *skipFiles,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Restore plan (%s): %d actions, %d unsupported\n", plan.PlanDigest[:12], len(plan.Actions), len(plan.Unsupported))
	for _, warning := range plan.Preflight.Warnings {
		fmt.Printf("  [warning] %s\n", warning)
	}
	for _, blocker := range plan.Preflight.Blockers {
		fmt.Printf("  [blocked] %s\n", blocker)
	}
	for _, a := range plan.Actions {
		fmt.Printf("  [plan] %s: %s (network=%t, administrator=%t)\n", a.ID, a.Title, a.RequiresNet, a.RequiresRoot)
	}
	for _, u := range plan.Unsupported {
		fmt.Printf("  [unsupported] %s\n", u)
	}
	if *dryRun {
		return nil
	}
	rep, err := restore.Execute(ctx, bundleDir, adapter, plan, *stateFile, *yes, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Restore complete: completed=%d skipped=%d failed=%d\n", rep.Completed, rep.Skipped, rep.Failed)
	return nil
}
