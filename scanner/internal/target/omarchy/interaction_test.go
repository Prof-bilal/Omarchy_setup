//go:build linux

package omarchy

import (
	"context"
	"testing"
)

type testInteraction struct {
	confirmed bool
	prompt    string
}

func (i *testInteraction) Confirm(_ context.Context, prompt string) (bool, error) {
	i.prompt = prompt
	return i.confirmed, nil
}

func (*testInteraction) Secret(context.Context, string) (string, error) { return "secret", nil }

func TestAskUsesInjectedInteractionWithoutTerminal(t *testing.T) {
	interaction := &testInteraction{confirmed: true}
	r := runner{ctx: context.Background(), interaction: interaction}
	ok, err := r.ask("Continue?")
	if err != nil || !ok || interaction.prompt != "Continue?" {
		t.Fatalf("ok=%v prompt=%q err=%v", ok, interaction.prompt, err)
	}
}
