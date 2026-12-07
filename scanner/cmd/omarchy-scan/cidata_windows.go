//go:build windows

package main

import (
	"context"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func cidata(ctx context.Context) []string {
	var result []string
	raw, _ := (execx.OSRunner{}).Output(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-Volume -FileSystemLabel cidata | Where-Object DriveLetter | ForEach-Object { $_.DriveLetter }")
	for _, letter := range strings.Fields(string(raw)) {
		if len(letter) == 1 {
			result = append(result, letter+`:\`)
		}
	}
	return result
}
