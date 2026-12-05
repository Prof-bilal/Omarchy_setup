package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
)

func TestAppReviewKeepsEssentialVBAOnWindows(t *testing.T) {
	var output bytes.Buffer
	detected := []apps.Detected{
		{ID: "winget:OBSProject.OBSStudio", Name: "OBS"},
		{ID: "scoop:obs-studio", Name: "OBS Studio"},
		{ID: "winget:Microsoft.Office", Name: "Office"},
		{ID: "winget:Adobe.Photoshop", Name: "Photoshop"},
		{Name: "Unknown editor"},
	}
	input := bufio.NewReader(strings.NewReader("y\n1\ny\nk\ny\nn\ny\n"))
	plan, err := reviewApps(detected, input, &output, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []apps.Choice{
		{App: "obs", Decision: "install", Route: "flathub"},
		{App: "photoshop", Decision: "install", Route: "gimp"},
		{App: "excel", Decision: "keep-windows", Essential: true},
		{Label: "Unknown editor", Decision: "later"},
	}
	if len(plan.Choices) != len(want) {
		t.Fatalf("choices: %+v", plan.Choices)
	}
	for i, choice := range plan.Choices {
		if choice != want[i] {
			t.Fatalf("choice %d: %+v, want %+v", i, choice, want[i])
		}
	}
	if !strings.Contains(output.String(), "Essential apps") || !strings.Contains(output.String(), "Compatibility unknown") {
		t.Fatal(output.String())
	}
}

func TestNoninteractiveReviewDoesNotSelectSubstitutes(t *testing.T) {
	var out bytes.Buffer
	items := []apps.Detected{{Name: "Photoshop", ID: "winget:Adobe.Photoshop"}, {Name: "Power BI", ID: "winget:Microsoft.PowerBI"}, {Name: "Internal App"}}
	plan, err := reviewApps(items, nil, &out, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range plan.Choices {
		if item.Decision != "later" || item.Route != "" {
			t.Fatalf("unexpected choice: %+v", item)
		}
	}
	if !strings.Contains(out.String(), "No verified alternative") || !strings.Contains(out.String(), "Compatibility unknown") {
		t.Fatal(out.String())
	}
}
