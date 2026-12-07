//go:build linux

package main

import (
	"context"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func cidata(ctx context.Context) []string {
	var result []string
	raw, _ := (execx.OSRunner{}).Output(ctx, "lsblk", "-nr", "-o", "LABEL,MOUNTPOINT")
	for _, line := range strings.Split(string(raw), "\n") {
		label, mount, ok := strings.Cut(line, " ")
		if ok && strings.EqualFold(label, "cidata") && strings.HasPrefix(mount, "/") {
			result = append(result, strings.ReplaceAll(mount, `\x20`, " "))
		}
	}
	return result
}
