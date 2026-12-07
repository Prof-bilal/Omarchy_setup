//go:build linux

package omarchy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func (r *runner) online() error {
	if err := r.context().Err(); err != nil {
		return err
	}
	if r.usesTerminalInteraction() && !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("phase-b requires a terminal")
	}
	var failed error
	if !r.done("vault") {
		failed = errors.Join(failed, r.importVault())
	}
	if r.setup == nil && r.appPlan == nil {
		return failed
	}
	if !r.hasConnection() {
		openWiFi, err := r.ask("Open Wi-Fi setup?")
		if err != nil {
			return err
		}
		if openWiFi {
			if _, err := exec.LookPath("nmtui"); err == nil {
				_ = r.command("nmtui", "connect")
			} else {
				_ = r.command("iwctl")
			}
		}
	}
	failed = errors.Join(failed, r.installAppPlan())
	if r.setup == nil {
		return failed
	}
	failed = errors.Join(failed, r.installRuntimes())
	for _, repo := range r.setup.Repos {
		if err := r.context().Err(); err != nil {
			return errors.Join(failed, err)
		}
		key := "repo:" + repo.Path
		if r.done(key) {
			continue
		}
		if repo.Auth != "ssh" {
			if err := r.record(key, "skipped", "HTTPS repository requires manual clone"); err != nil {
				return err
			}
			continue
		}
		if err := r.clone(repo); err != nil {
			if err := r.record(key, "failed", err.Error()); err != nil {
				return err
			}
			failed = errors.Join(failed, fmt.Errorf("clone failed for %s: %w", repo.Path, err))
		} else if err := r.record(key, "completed", ""); err != nil {
			return err
		}
	}
	if err := r.context().Err(); err != nil {
		return errors.Join(failed, err)
	}
	fmt.Println("See omarchy-auto-setup status for results and retry to resume.")
	return failed
}
func (r *runner) installRuntimes() error {
	var failed error
	tools := make([]string, 0, len(r.setup.Runtimes))
	for tool := range r.setup.Runtimes {
		tools = append(tools, tool)
	}
	slices.Sort(tools)
	for _, tool := range tools {
		if err := r.context().Err(); err != nil {
			return errors.Join(failed, err)
		}
		version := r.setup.Runtimes[tool]
		key := "runtime:" + tool + "@" + version
		if r.done(key) {
			continue
		}
		if err := r.commandUntilDone("mise", "install", tool+"@"+version); err != nil {
			if err := r.record(key, "failed", "mise install failed"); err != nil {
				return err
			}
			failed = errors.Join(failed, fmt.Errorf("runtime %s could not be installed", tool))
		} else if err := r.record(key, "completed", ""); err != nil {
			return err
		}
	}
	return failed
}
func (r *runner) hasConnection() bool {
	data, err := r.processRunner().Output(r.context(), "nmcli", "-t", "-f", "STATE", "general")
	return err == nil && strings.TrimSpace(string(data)) == "connected"
}
func (r *runner) importVault() error {
	info, err := r.bundle.Lstat("vault.age")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > profile.MaxVault {
		return errors.New("invalid vault file")
	}
	unlock, err := r.ask("Unlock and import credentials from the setup vault?")
	if err != nil {
		return err
	}
	if !unlock {
		return r.record("vault", "deferred", "unlock declined")
	}
	f, err := r.bundle.Open("vault.age")
	if err != nil {
		return err
	}
	defer f.Close()
	pass, err := r.interaction.Secret(r.context(), "Vault passphrase: ")
	if err != nil {
		return r.record("vault", "deferred", "unlock cancelled")
	}
	entries, err := vault.Unpack(f, pass)
	if err != nil {
		return errors.Join(err, r.record("vault", "failed", "could not decrypt or validate vault"))
	}
	home, err := os.OpenRoot(r.home)
	if err != nil {
		return err
	}
	defer home.Close()
	status := "completed"
	for _, entry := range entries {
		if err := r.context().Err(); err != nil {
			return err
		}
		key := "import:" + entry.Name
		if r.done(key) {
			continue
		}
		if strings.HasPrefix(entry.Name, ".omarchy-setup/system/etc/") {
			if err := r.record(key, "deferred", "allowlisted /etc file is encrypted for manual recovery; it is never written automatically"); err != nil {
				return err
			}
			if status == "completed" {
				status = "deferred"
			}
			continue
		}
		activate := true
		if profile.AIPaths[entry.Name] != "" {
			activate, err = r.ask("Activate " + entry.Name + " from the vault?")
			if err != nil {
				return err
			}
		}
		if profile.AIPaths[entry.Name] != "" && !activate {
			if err := r.record(key, "deferred", "activation declined"); err != nil {
				return err
			}
			if status == "completed" {
				status = "deferred"
			}
			continue
		}
		if err := vault.Restore(home, entry); err != nil {
			if err := r.record(key, "failed", "could not restore file; check existing file and permissions"); err != nil {
				return err
			}
			status = "failed"
			continue
		}
		if err := r.record(key, "completed", ""); err != nil {
			return err
		}
	}
	return r.record("vault", status, "")
}

type mappings struct {
	Version  int               `json:"schema_version"`
	Packages map[string]string `json:"packages"`
	Fonts    map[string]struct {
		Name    string `json:"name"`
		Package string `json:"pacman_pkg"`
	} `json:"fonts"`
}

func (r *runner) packages(selected []string) error {
	var canonical []string
	if r.setup != nil {
		canonical = r.setup.Apps
	}
	if len(selected) == 0 && len(canonical) == 0 && (r.style == nil || r.style.Font == "") {
		return nil
	}
	dir := os.Getenv("OMARCHY_SETUP_MAPPINGS_DIR")
	if dir == "" {
		dir = "/usr/share/omarchy-setup/mappings"
	}
	var m mappings
	for _, name := range []string{"apps.json", "fonts.json"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
		if m.Version != 1 {
			return errors.New("unsupported package mappings")
		}
	}
	pending := map[string]bool{}
	for _, pkg := range selected {
		if err := r.context().Err(); err != nil {
			return err
		}
		if !r.done("package:" + pkg) {
			pending[pkg] = true
		}
	}
	for _, app := range canonical {
		if err := r.context().Err(); err != nil {
			return err
		}
		pkg := m.Packages[app]
		if pkg == "" {
			if err := r.record("app:"+app, "skipped", "no official Arch package mapping"); err != nil {
				return err
			}
		} else if !r.done("package:" + pkg) {
			pending[pkg] = true
		}
	}
	var mappedFont string
	if r.style != nil && !r.installedFont(r.style.Font) {
		font := m.Fonts[strings.ToLower(r.style.Font)]
		if font.Package != "" {
			mappedFont = font.Name
			if !r.done("package:" + font.Package) {
				pending[font.Package] = true
			}
		}
	}
	applyFont := func() error {
		if mappedFont == "" || !r.done("appearance") {
			return nil
		}
		return r.terminalFont(mappedFont)
	}
	keys := make([]string, 0, len(pending))
	for pkg := range pending {
		if err := r.context().Err(); err != nil {
			return err
		}
		if r.quiet("pacman", "-Q", "--", pkg) == nil {
			if err := r.record("package:"+pkg, "completed", "already installed"); err != nil {
				return err
			}
			continue
		}
		keys = append(keys, pkg)
	}
	if len(keys) == 0 {
		return applyFont()
	}
	slices.Sort(keys)
	proceed, err := r.ask("Run a full Arch system upgrade and install the selected packages?")
	if err != nil {
		return err
	}
	if !proceed {
		for _, pkg := range keys {
			if err := r.record("package:"+pkg, "deferred", "package install declined"); err != nil {
				return err
			}
		}
		return nil
	}
	if err := r.commandUntilDone("sudo", "pacman", "-Syu"); err != nil {
		for _, pkg := range keys {
			if err := r.record("package:"+pkg, "failed", "full system upgrade failed"); err != nil {
				return err
			}
		}
		return errors.New("full system upgrade failed; package installation paused")
	}
	var failed error
	for _, pkg := range keys {
		if err := r.context().Err(); err != nil {
			return errors.Join(failed, err)
		}
		qualified := ""
		for _, repo := range []string{"core", "extra"} {
			candidate := repo + "/" + pkg
			if r.quiet("pacman", "-Si", "--", candidate) == nil {
				qualified = candidate
				break
			}
		}
		status, reason := "completed", ""
		if qualified == "" {
			status, reason = "missing", "package unavailable in official repositories"
		} else if r.commandUntilDone("sudo", "pacman", "-S", "--needed", "--", qualified) != nil {
			status, reason = "failed", "pacman install failed"
			failed = errors.Join(failed, fmt.Errorf("package %s could not be installed", pkg))
		}
		if err := r.record("package:"+pkg, status, reason); err != nil {
			return err
		}
	}
	return errors.Join(failed, applyFont())
}
func (r *runner) clone(repo profile.Repo) error {
	if err := r.context().Err(); err != nil {
		return err
	}
	parent := filepath.Join(r.home, "Projects")
	if err := os.Mkdir(parent, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() {
		return errors.New("Projects is not a directory")
	}
	dest := filepath.Join(r.home, filepath.FromSlash(repo.Path))
	if filepath.Dir(dest) != parent {
		return errors.New("unsupported repository destination")
	}
	if info, err := os.Lstat(dest); err == nil {
		if info.IsDir() {
			data, err := r.processRunner().Output(r.context(), "git", "-C", dest, "config", "--local", "--get", "remote.origin.url")
			if err == nil && strings.TrimSpace(string(data)) == repo.Remote {
				return nil
			}
		}
		return errors.New("destination already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".omarchy-clone-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	args := []string{"-c", "core.hooksPath=/dev/null", "clone", "--no-recurse-submodules"}
	if repo.Branch != "" {
		args = append(args, "--branch", repo.Branch)
	}
	args = append(args, "--", repo.Remote, stage)
	if err := r.processRunner().RunProcess(r.context(), execx.Process{Name: "git", Args: args, Env: []string{"GIT_SSH_COMMAND=ssh -o StrictHostKeyChecking=ask"}, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Timeout: 2 * time.Hour}); err != nil {
		return errors.New("git clone failed")
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("destination appeared during clone")
	}
	return unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, dest, unix.RENAME_NOREPLACE)
}
