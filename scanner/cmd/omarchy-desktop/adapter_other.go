//go:build !linux

package main

import (
	"errors"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/target"
)

func targetAdapter(string) (target.Adapter, error) {
	return nil, errors.New("restore must be planned and run on the target Linux system")
}
