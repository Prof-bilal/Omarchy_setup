//go:build linux

package omarchy

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
)

const (
	verifiedRemote = "omarchy-setup-flathub-verified"
	flathubURL     = "https://dl.flathub.org/repo"
)

func (r *runner) installAppPlan() error {
	if err := r.context().Err(); err != nil {
		return err
	}
	arch, flatpaks := map[string][]string{}, map[string][]string{}
	if r.appPlan != nil {
		for _, choice := range r.appPlan.Choices {
			if err := r.context().Err(); err != nil {
				return err
			}
			entry, known := apps.Lookup(choice.App)
			key, label := "app:"+choice.App, choice.Label
			if choice.App == "" {
				key = "app-followup:" + choice.Label
			}
			if known {
				label = entry.Name
			} else if label == "" {
				label = choice.App
			}
			if r.done(key) {
				continue
			}
			status, note := "follow-up", "Compatibility unknown. Check before switching."
			switch choice.Decision {
			case "skip":
				if err := r.record(key, "skipped", "declined during Windows review"); err != nil {
					return err
				}
				continue
			case "keep-windows":
				note = "Keep Windows for this app. " + apps.WindowsVM
				if known && entry.Note != "" {
					note = entry.Note + " " + note
				}
			case "later":
				if known {
					note = "Decision deferred."
					if entry.Note != "" {
						note += " " + entry.Note
					}
				}
			case "manual", "install":
				route, ok := entry.Route(choice.Route)
				if !known || !ok {
					note = "Selected route is unavailable in this catalog. Review manually."
				} else if choice.Decision == "manual" && route.Kind == "manual" {
					note = "Manual setup: " + route.Name + " — " + route.URL
				} else if choice.Decision == "install" && route.Kind == "arch" {
					fmt.Printf("  %s → %s (Arch)\n", label, route.Name)
					arch[route.Package] = append(arch[route.Package], key)
					continue
				} else if choice.Decision == "install" && route.Kind == "flatpak" {
					fmt.Printf("  %s → %s (verified Flathub)\n", label, route.Name)
					flatpaks[route.Package] = append(flatpaks[route.Package], key)
					continue
				} else {
					note = "Selected route requires manual review."
				}
			}
			if choice.Essential {
				note = "Essential app. " + note
			}
			fmt.Printf("%s — %s\n", label, note)
			if err := r.record(key, status, note); err != nil {
				return err
			}
		}
	}
	if len(arch)+len(flatpaks) > 0 {
		install, err := r.ask("Install the apps selected in Windows?")
		if err != nil {
			return err
		}
		if !install {
			for _, group := range []map[string][]string{arch, flatpaks} {
				for _, keys := range group {
					if err := r.recordApps(keys, "deferred", "install declined"); err != nil {
						return err
					}
				}
			}
			return r.packages(nil)
		}
	}
	selected := make([]string, 0, len(arch)+1)
	for pkg := range arch {
		selected = append(selected, pkg)
	}
	if len(flatpaks) > 0 {
		if _, err := exec.LookPath("flatpak"); err != nil {
			selected = append(selected, "flatpak")
		}
	}
	failed := r.packages(selected)
	for pkg, keys := range arch {
		status := r.progress.Steps["package:"+pkg]
		if status.Status == "" {
			status = result{"failed", "Arch package installation did not complete"}
		}
		if err := r.recordApps(keys, status.Status, status.Reason); err != nil {
			return errors.Join(failed, err)
		}
	}
	return errors.Join(failed, r.installFlatpaks(flatpaks))
}

func (r *runner) recordApps(keys []string, status, note string) error {
	for _, key := range keys {
		if err := r.record(key, status, note); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) installFlatpaks(selected map[string][]string) error {
	if len(selected) == 0 {
		return nil
	}
	ids := make([]string, 0, len(selected))
	for id, keys := range selected {
		if r.quiet("flatpak", "info", "--user", "app/"+id+"//stable") == nil || r.quiet("flatpak", "info", "--system", "app/"+id+"//stable") == nil {
			if err := r.recordApps(keys, "completed", "already installed"); err != nil {
				return err
			}
		} else {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	if err := r.prepareVerifiedRemote(); err != nil {
		for _, id := range ids {
			if recordErr := r.recordApps(selected[id], "failed", err.Error()); recordErr != nil {
				return errors.Join(err, recordErr)
			}
		}
		return err
	}
	var failed error
	for _, id := range ids {
		if err := r.context().Err(); err != nil {
			return errors.Join(failed, err)
		}
		out, err := r.processRunner().Output(r.context(), "flatpak", "remote-info", "--user", "--show-ref", verifiedRemote, id+"//stable")
		ref := strings.Split(strings.TrimSpace(string(out)), "/")
		status, note := "completed", ""
		if err != nil || len(ref) != 4 || ref[0] != "app" || ref[1] != id || ref[3] != "stable" {
			status, note = "follow-up", "App is unavailable from verified Flathub. Check verification and connectivity before retrying."
			failed = errors.Join(failed, fmt.Errorf("%s could not be verified for installation", id))
		} else if err := r.commandUntilDone("flatpak", "install", "--user", "--assumeyes", "--noninteractive", verifiedRemote, strings.Join(ref, "/")); err != nil {
			status, note = "failed", "verified Flathub installation failed"
			failed = errors.Join(failed, fmt.Errorf("Flatpak install failed for %s", id))
		}
		if err := r.recordApps(selected[id], status, note); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

func (r *runner) prepareVerifiedRemote() error {
	if _, err := exec.LookPath("flatpak"); err != nil {
		return errors.New("Flatpak is unavailable. Approve package installation or install it manually and retry.")
	}
	if err := r.commandUntilDone("flatpak", "remote-add", "--user", "--if-not-exists", "--subset=verified", verifiedRemote, flathubURL+"/flathub.flatpakrepo"); err != nil {
		return errors.New("could not configure verified Flathub")
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) {
		dataHome = filepath.Join(r.home, ".local", "share")
	}
	data, err := os.ReadFile(filepath.Join(dataHome, "flatpak", "repo", "config"))
	if err != nil || !isVerifiedRemoteConfig(string(data)) {
		return errors.New("the project's Flathub remote does not match the verified configuration")
	}
	return nil
}

func isVerifiedRemoteConfig(config string) bool {
	found := false
	values := map[string]string{}
	for _, line := range strings.Split(config, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			found = line == `[remote "`+verifiedRemote+`"]`
		} else if found {
			if key, value, ok := strings.Cut(line, "="); ok {
				values[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	return strings.TrimRight(values["url"], "/") == flathubURL &&
		values["gpg-verify"] == "true" && values["xa.subset"] == "verified" &&
		values["xa.disable"] != "true"
}
