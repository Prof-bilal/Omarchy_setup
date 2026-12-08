//go:build linux

package main

import (
	"errors"
	"os"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/fedora"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/omarchy"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target/ubuntu"
)

func targetAdapter(id string) (target.Adapter, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	runner := execx.OSRunner{}
	switch id {
	case "omarchy":
		return omarchy.BundleAdapter{Runner: runner, TargetHome: home}, nil
	case "ubuntu":
		return ubuntu.Adapter{Runner: runner, TargetHome: home}, nil
	case "fedora":
		return fedora.Adapter{Runner: runner, TargetHome: home}, nil
	default:
		return nil, errors.New("unsupported target")
	}
}
