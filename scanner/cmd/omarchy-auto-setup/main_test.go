//go:build linux

package main

import (
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
)

func TestParseRequestPreservesSupportedOperations(t *testing.T) {
	req, err := parseRequest([]string{"retry"})
	if err != nil || req.TargetID != "omarchy" || req.Operation != engine.TargetRetry {
		t.Fatalf("request=%+v err=%v", req, err)
	}
	req, err = parseRequest([]string{"stage", "source", "destination"})
	if err != nil || req.Operation != engine.TargetStage || req.Source != "source" || req.Destination != "destination" {
		t.Fatalf("request=%+v err=%v", req, err)
	}
	if _, err := parseRequest([]string{"unknown"}); err == nil {
		t.Fatal("unknown operation accepted")
	}
}
