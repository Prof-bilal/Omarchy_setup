//go:build linux

package omarchy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"golang.org/x/term"
)

type result struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}
type progress struct {
	Version int               `json:"schema_version"`
	Steps   map[string]result `json:"steps"`
}
type runner struct {
	ctx         context.Context
	commands    execx.Runner
	report      func(engine.ProgressEvent)
	appPlan     *apps.Plan
	home, state string
	bundle      *os.Root
	setup       *profile.Setup
	style       *profile.Style
	progress    progress
	interaction engine.Interaction
	input       *bufio.Reader
}

func (r *runner) run(args []string) error {
	if len(args) == 3 && args[0] == "stage" {
		return StageContext(r.context(), args[1], args[2])
	}
	if err := r.context().Err(); err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New("usage: omarchy-auto-setup phase-a|phase-b|run|status|retry|rollback-theme")
	}
	if os.Geteuid() == 0 {
		return errors.New("run setup as the target desktop user")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	state := os.Getenv("OMARCHY_SETUP_STATE_DIR")
	if state == "" {
		state = filepath.Join(home, ".local", "state", profile.Directory)
	}
	root, err := os.OpenRoot(state)
	if err != nil {
		return err
	}
	defer root.Close()
	lock, err := root.OpenFile(".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("setup is already running")
	}
	r.home, r.state, r.bundle = home, state, root
	r.progress = progress{1, map[string]result{}}
	if r.commands == nil {
		r.commands = execx.OSRunner{}
	}
	data, err := profile.Read(root, "state.json", 1<<20)
	if err == nil {
		if err := json.Unmarshal(data, &r.progress); err != nil || r.progress.Version != 1 || r.progress.Steps == nil {
			return errors.New("invalid setup state")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if args[0] == "status" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(r.progress)
	}
	if args[0] == "rollback-theme" {
		return r.rollback()
	}
	r.setup, err = profile.Decode[profile.Setup](root, "setup_profile.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r.style, err = profile.Decode[profile.Style](root, "style_profile.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r.appPlan, err = profile.Decode[apps.Plan](root, apps.PlanFile)
	if err != nil {
		r.appPlan = nil
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "Ignoring invalid Windows app plan")
		}
	}
	switch args[0] {
	case "phase-a":
		return r.appearance()
	case "phase-b":
		return r.online()
	case "first-login":
		if r.usesTerminalInteraction() && !term.IsTerminal(int(os.Stdin.Fd())) {
			return errors.New("first login requires a terminal")
		}
		err := r.online()
		if cancelErr := r.context().Err(); cancelErr != nil {
			return cancelErr
		}
		marker := atomicFile(filepath.Join(r.state, "first-login.done"), nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if r.usesTerminalInteraction() {
			fmt.Print("Press Enter to close. Run omarchy-auto-setup retry to resume. ")
			_, _ = r.input.ReadString('\n')
		}
		return errors.Join(err, marker)
	case "run", "retry":
		appearanceErr := r.appearance()
		return errors.Join(appearanceErr, r.online())
	default:
		return errors.New("unknown setup command")
	}
}

func Run(ctx context.Context, args []string, report func(engine.ProgressEvent)) error {
	return RunWithInteraction(ctx, args, report, nil)
}

func RunWithInteraction(ctx context.Context, args []string, report func(engine.ProgressEvent), interaction engine.Interaction) error {
	if ctx == nil {
		return errors.New("setup context is required")
	}
	var input *bufio.Reader
	if interaction == nil {
		input = bufio.NewReader(os.Stdin)
		interaction = terminalInteraction{input: input}
	}
	r := runner{ctx: ctx, commands: execx.OSRunner{}, report: report, interaction: interaction, input: input}
	return r.run(args)
}

func (r *runner) record(key, status, reason string) error {
	r.progress.Steps[key] = result{status, reason}
	if err := profile.WriteJSON(filepath.Join(r.state, "state.json"), r.progress); err != nil {
		return err
	}
	f, err := r.bundle.OpenFile("setup.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintln(f, key, status, reason)
	if err == nil && r.report != nil {
		r.report(engine.ProgressEvent{Phase: key, Status: status, Message: reason, At: time.Now().UTC()})
	}
	return err
}
func (r *runner) done(key string) bool { return r.progress.Steps[key].Status == "completed" }
func (r *runner) ask(prompt string) (bool, error) {
	interaction := r.interaction
	if interaction == nil {
		interaction = terminalInteraction{input: r.input}
	}
	return interaction.Confirm(r.context(), prompt)
}

func (r *runner) usesTerminalInteraction() bool {
	_, ok := r.interaction.(terminalInteraction)
	return ok
}

type terminalInteraction struct{ input *bufio.Reader }

func (t terminalInteraction) Confirm(_ context.Context, prompt string) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, errors.New("confirmation requires an interaction provider")
	}
	fmt.Print(prompt + " [y/N] ")
	answer, err := t.input.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(answer), "y"), nil
}

func (terminalInteraction) Secret(_ context.Context, prompt string) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("secret input requires an interaction provider")
	}
	fmt.Fprint(os.Stderr, prompt)
	secret, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return string(secret), err
}
func (r *runner) command(name string, args ...string) error {
	return r.processRunner().RunProcess(r.context(), execx.Process{Name: name, Args: args, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Timeout: 2 * time.Hour})
}
func (r *runner) commandUntilDone(name string, args ...string) error {
	// Package managers can leave the system inconsistent if killed mid-transaction.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.context()), 2*time.Hour)
	defer cancel()
	return r.processRunner().RunProcess(ctx, execx.Process{Name: name, Args: args, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
}
func (r *runner) quiet(name string, args ...string) error {
	return r.processRunner().Run(r.context(), name, args...)
}

func (r *runner) processRunner() execx.Runner {
	if r.commands == nil {
		return execx.OSRunner{}
	}
	return r.commands
}

func (r *runner) context() context.Context {
	if r.ctx == nil {
		return context.Background()
	}
	return r.ctx
}

func Stage(source, dest string) error {
	return StageContext(context.Background(), source, dest)
}

func StageContext(ctx context.Context, source, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() {
		return errors.New("invalid setup bundle directory")
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer root.Close()
	files := map[string][]byte{}
	if _, err := profile.Decode[profile.Setup](root, "setup_profile.json"); err == nil {
		files["setup_profile.json"], err = profile.Read(root, "setup_profile.json", 1<<20)
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if style, err := profile.Decode[profile.Style](root, "style_profile.json"); err == nil {
		files["style_profile.json"], err = profile.Read(root, "style_profile.json", 1<<20)
		if err != nil {
			return err
		}
		if style.Wallpaper != "" {
			info, err := root.Lstat("backgrounds")
			if err != nil || !info.IsDir() {
				return errors.New("invalid wallpaper directory")
			}
			files[style.Wallpaper], err = profile.Read(root, style.Wallpaper, profile.MaxWallpaper)
			if err != nil {
				return err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if data, err := profile.Read(root, "vault.age", profile.MaxVault); err == nil {
		if !strings.HasPrefix(string(data[:min(len(data), 22)]), "age-encryption.org/v1\n") {
			return errors.New("invalid age header")
		}
		files["vault.age"] = data
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if plan, err := profile.Decode[apps.Plan](root, apps.PlanFile); err == nil {
		data, err := json.Marshal(plan)
		if err != nil {
			return err
		}
		files[apps.PlanFile] = data
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "Ignoring invalid Windows app plan")
	}
	if len(files) == 0 {
		return errors.New("empty setup bundle")
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("bundle destination already exists")
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for name, data := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		dest := filepath.Join(tmp, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0600); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func copyFile(src, dest string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return atomicFile(dest, data)
}
func atomicFile(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dest), ".setup-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := io.Copy(f, bytes.NewReader(data)); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), dest)
}
