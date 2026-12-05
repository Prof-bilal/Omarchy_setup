package execx

import (
	"context"
	"io"
	"os"
	"os/exec"
	"time"
)

// Runner is the process boundary used by source scanners.
type Runner interface {
	Output(context.Context, string, ...string) ([]byte, error)
	Run(context.Context, string, ...string) error
	RunProcess(context.Context, Process) error
}

type Process struct {
	Name    string
	Args    []string
	Env     []string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Timeout time.Duration
}

type OSRunner struct {
	Timeout time.Duration
}

func (r OSRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := r.commandContext(ctx)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

func (r OSRunner) Run(ctx context.Context, name string, args ...string) error {
	ctx, cancel := r.commandContext(ctx)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

func (r OSRunner) RunProcess(ctx context.Context, process Process) error {
	if process.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, process.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, process.Name, process.Args...)
	cmd.Env = append(os.Environ(), process.Env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = process.Stdin, process.Stdout, process.Stderr
	return cmd.Run()
}

func (r OSRunner) commandContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}
