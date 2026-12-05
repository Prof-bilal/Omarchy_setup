package main

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
)

func reviewApps(detected []apps.Detected, input *bufio.Reader, out io.Writer, interactive bool) (apps.Plan, error) {
	catalog := apps.Catalog()
	plan := apps.Plan{Version: 1, Choices: []apps.Choice{}}
	entries := map[string]apps.Entry{}
	unknown := map[string]string{}
	for _, item := range detected {
		item.ID, item.Name, item.Publisher = apps.Label(item.ID), apps.Label(item.Name), apps.Label(item.Publisher)
		if item.Name == "" {
			continue
		}
		if entry, ok := apps.Match(catalog, item); ok {
			entries[entry.ID] = entry
		} else {
			unknown[strings.ToLower(item.Name)] = item.Name
		}
	}
	var same, review []apps.Entry
	for _, entry := range catalog {
		if _, ok := entries[entry.ID]; !ok {
			continue
		}
		if len(entry.Routes) == 1 && entry.Routes[0].SameApp && entry.Routes[0].Kind != "manual" {
			same = append(same, entry)
		} else {
			review = append(review, entry)
		}
	}
	ask := func(prompt string) string {
		if !interactive {
			return ""
		}
		fmt.Fprint(out, prompt)
		answer, _ := input.ReadString('\n')
		return strings.ToLower(strings.TrimSpace(answer))
	}
	if len(same) > 0 {
		fmt.Fprintln(out, "\nSame apps available on Omarchy")
		for _, app := range same {
			fmt.Fprintf(out, "  %s (%s)\n", app.Name, app.Routes[0].Kind)
			if app.Note != "" {
				fmt.Fprintln(out, "   ", app.Note)
			}
		}
		install := ask("Queue these same apps for first login? [y/N] ") == "y"
		for _, app := range same {
			choice := apps.Choice{App: app.ID, Decision: "later"}
			if install {
				choice.Decision = "install"
				choice.Route = app.Routes[0].ID
			}
			plan.Choices = append(plan.Choices, choice)
		}
	}
	decide := func(choice apps.Choice, routes []apps.Route) apps.Choice {
		var prompt strings.Builder
		for i, route := range routes {
			description := "Alternative"
			if route.SameApp {
				description = "Same app"
			}
			fmt.Fprintf(out, "  %d. %s — %s (%s)\n", i+1, description, route.Name, route.Kind)
			if route.URL != "" {
				fmt.Fprintln(out, "     "+route.URL)
			}
			fmt.Fprintf(&prompt, "%d/", i+1)
		}
		answer := ask(prompt.String() + "[k]eep Windows / [l]ater / [s]kip (default later): ")
		choice.Decision = "later"
		switch answer {
		case "k":
			choice.Decision = "keep-windows"
			fmt.Fprintf(out, "  Windows VM guidance: %s\n", apps.WindowsVM)
		case "s":
			choice.Decision = "skip"
		default:
			if i, err := strconv.Atoi(answer); err == nil && i >= 1 && i <= len(routes) {
				route := routes[i-1]
				choice.Route, choice.Decision = route.ID, "install"
				if route.Kind == "manual" {
					choice.Decision = "manual"
				}
			}
		}
		if choice.Decision == "later" || choice.Decision == "keep-windows" {
			choice.Essential = ask("Is this app essential to your work? [y/N] ") == "y"
		}
		return choice
	}
	for _, app := range review {
		fmt.Fprintf(out, "\n%s\n", app.Name)
		if app.Note != "" {
			fmt.Fprintln(out, "  "+app.Note)
		}
		for _, source := range app.Sources {
			fmt.Fprintln(out, "  "+source)
		}
		routes := app.Routes
		if app.ID == "excel" && interactive && ask("Do you need to run VBA macros? [y/N] ") == "y" {
			fmt.Fprintln(out, "  No verified Linux replacement for this VBA workflow.")
			routes = nil
		}
		if len(app.Routes) == 0 {
			fmt.Fprintln(out, "  No verified alternative for this workflow.")
		}
		plan.Choices = append(plan.Choices, decide(apps.Choice{App: app.ID}, routes))
	}
	labels := make([]string, 0, len(unknown))
	for _, name := range unknown {
		labels = append(labels, name)
	}
	slices.Sort(labels)
	reviewUnknown := false
	if len(labels) > 0 && interactive {
		fmt.Fprintln(out, "\nCompatibility unknown. Check before switching:")
		for _, name := range labels {
			fmt.Fprintln(out, "  "+name)
		}
		reviewUnknown = ask("Review unknown apps individually? [y/N] ") == "y"
	}
	for _, name := range labels {
		choice := apps.Choice{Label: name, Decision: "later"}
		if reviewUnknown {
			fmt.Fprintln(out, "\n"+name)
			choice = decide(choice, nil)
		} else if !interactive {
			fmt.Fprintln(out, "Compatibility unknown. Check before switching:", name)
		}
		plan.Choices = append(plan.Choices, choice)
	}
	var essential []string
	for _, choice := range plan.Choices {
		if !choice.Essential {
			continue
		}
		name := choice.Label
		if entry, ok := entries[choice.App]; ok {
			name = entry.Name
		}
		essential = append(essential, name)
	}
	if len(essential) > 0 {
		fmt.Fprintln(out, "Essential apps still require Windows or further review:", strings.Join(essential, ", "))
		if ask("Save these decisions with the export? [y/N] ") != "y" {
			return plan, aborted
		}
	}
	if len(plan.Choices) > 0 {
		fmt.Fprintln(out, "The export includes your selected installs and app follow-up list.")
	}
	return plan, plan.Validate()
}
