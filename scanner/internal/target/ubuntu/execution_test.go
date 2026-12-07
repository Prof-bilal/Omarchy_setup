package ubuntu

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

type packageRunner struct {
	execx.Runner
	command []string
	err     error
}

func (r *packageRunner) Run(_ context.Context, name string, args ...string) error {
	r.command = append([]string{name}, args...)
	return r.err
}

func TestTargetReleaseAndPackageExecution(t *testing.T) {
	ctx := context.Background()
	runner := &packageRunner{}
	a := Adapter{
		Runner:     runner,
		System:     fstest.MapFS{"etc/os-release": {Data: []byte("ID=ubuntu\nVERSION_ID=\"24.04\"\n")}},
		TargetHome: t.TempDir(),
	}
	pre, err := a.Preflight(ctx, manifest.Manifest{})
	if err != nil || len(pre.Blockers) != 0 || !pre.NetworkUnchecked {
		t.Fatalf("supported release: %+v, %v", pre, err)
	}
	a.System = fstest.MapFS{"etc/os-release": {Data: []byte("ID=fedora\nVERSION_ID=\"24.04\"\n")}}
	pre, err = a.Preflight(ctx, manifest.Manifest{})
	if err != nil || len(pre.Blockers) != 1 {
		t.Fatalf("wrong distro: %+v, %v", pre, err)
	}
	a.System = fstest.MapFS{"etc/os-release": {Data: []byte("ID=ubuntu\nVERSION_ID=\"0\"\n")}}
	pre, err = a.Preflight(ctx, manifest.Manifest{})
	if err != nil || len(pre.Blockers) != 1 {
		t.Fatalf("wrong release: %+v, %v", pre, err)
	}

	action := target.Action{Kind: target.KindPackage, TargetRef: "apt:fd-find"}
	a.DryRun = true
	res, err := a.Apply(ctx, "", manifest.Manifest{}, action)
	if err != nil || res.Status != "skipped" || runner.command != nil {
		t.Fatalf("dry run reached package manager: %+v, %v, %v", res, err, runner.command)
	}
	a.DryRun = false
	runner.err = errors.New("fixture transaction lock")
	if _, err := a.Apply(ctx, "", manifest.Manifest{}, action); !errors.Is(err, runner.err) {
		t.Fatalf("transaction failure not returned: %v", err)
	}
	want := []string{"apt-get", "install", "-y", "--no-remove", "--", "fd-find"}
	if !reflect.DeepEqual(runner.command, want) {
		t.Fatalf("command = %q, want %q", runner.command, want)
	}
	runner.command = nil
	action.TargetRef = "apt:unmapped"
	if _, err := a.Apply(ctx, "", manifest.Manifest{}, action); err == nil || runner.command != nil {
		t.Fatalf("unmapped action reached package manager: %v, %v", err, runner.command)
	}
}
