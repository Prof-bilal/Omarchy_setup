//go:build darwin

package main

import (
	"context"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/macos"
)

func cidata(ctx context.Context) []string {
	return macos.CIDATAVolumes(ctx, execx.OSRunner{})
}
