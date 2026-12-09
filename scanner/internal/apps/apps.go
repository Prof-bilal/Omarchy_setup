package apps

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const PlanFile = "app_plan.json"
const WindowsVM = "https://omarchy.org/manual/windows-vm/"

//go:embed catalog.json
var catalogData []byte

type Detected struct {
	ID        string
	Name      string
	Publisher string
}

type Route struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Package string `json:"package"`
	SameApp bool   `json:"same_app"`
	URL     string `json:"url"`
}

type Entry struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Aliases    []string `json:"aliases"`
	Note       string   `json:"note"`
	Routes     []Route  `json:"routes"`
	Sources    []string `json:"sources"`
	VerifiedOn string   `json:"verified_on"`
}

type Plan struct {
	Version int      `json:"schema_version"`
	Choices []Choice `json:"choices"`
}

type Choice struct {
	App       string `json:"app,omitempty"`
	Label     string `json:"label,omitempty"`
	Decision  string `json:"decision"`
	Route     string `json:"route,omitempty"`
	Essential bool   `json:"essential,omitempty"`
}

func Catalog() []Entry {
	var catalog struct {
		Version int     `json:"schema_version"`
		Entries []Entry `json:"entries"`
	}
	if err := json.Unmarshal(catalogData, &catalog); err != nil || catalog.Version != 1 {
		panic("invalid bundled app catalog")
	}
	return catalog.Entries
}

func (e Entry) Route(id string) (Route, bool) {
	for _, route := range e.Routes {
		if route.ID == id {
			return route, true
		}
	}
	return Route{}, false
}

func Lookup(id string) (Entry, bool) {
	for _, entry := range Catalog() {
		if entry.ID == id {
			return entry, true
		}
	}
	return Entry{}, false
}

// Identity matches use a published app ID or a reviewed publisher and name pair.
func Match(catalog []Entry, app Detected) (Entry, bool) {
	var matched Entry
	for _, entry := range catalog {
		match := slices.ContainsFunc(entry.Aliases, func(alias string) bool {
			return strings.EqualFold(alias, app.ID) ||
				(app.Publisher != "" && strings.EqualFold(alias, "name:"+app.Publisher+"|"+app.Name))
		})
		if source, name, ok := strings.Cut(app.ID, ":"); ok {
			for _, route := range entry.Routes {
				match = match || (route.Package != "" && strings.EqualFold(route.Package, name) &&
					(source == "pacman" && route.Kind == "arch" || source == "flatpak" && route.Kind == "flatpak"))
			}
		}
		if match {
			if matched.ID != "" {
				return Entry{}, false
			}
			matched = entry
		}
	}
	return matched, matched.ID != ""
}

func Label(value string) string {
	value = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, value))
	rs := []rune(value)
	return string(rs[:min(120, len(rs))])
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func (p Plan) Validate() error {
	if p.Version != 1 || p.Choices == nil || len(p.Choices) > 2048 {
		return errors.New("invalid app plan header")
	}
	seen := map[string]bool{}
	for _, choice := range p.Choices {
		key := choice.App
		if key == "" {
			key = "label:" + strings.ToLower(choice.Label)
		}
		if seen[key] || (choice.App == "" && choice.Label == "") ||
			(choice.App != "" && (!idPattern.MatchString(choice.App) || choice.Label != "")) ||
			choice.Label != Label(choice.Label) {
			return errors.New("invalid or duplicate app identity")
		}
		seen[key] = true
		switch choice.Decision {
		case "install", "manual":
			if choice.App == "" || !idPattern.MatchString(choice.Route) || choice.Essential {
				return errors.New("invalid app route")
			}
		case "keep-windows", "later", "skip":
			if choice.Route != "" || (choice.Decision == "skip" && choice.Essential) {
				return errors.New("invalid app disposition")
			}
		default:
			return fmt.Errorf("invalid app decision")
		}
	}
	return nil
}
