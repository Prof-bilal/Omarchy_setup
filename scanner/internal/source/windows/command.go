package windows

import (
	"context"
	"encoding/binary"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

func output(ctx context.Context, commands execx.Runner, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := commands.Output(ctx, name, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(windowsText(data)), nil
}

func windowsText(data []byte) string {
	if len(data) < 2 || (data[1] != 0 && binary.LittleEndian.Uint16(data) != 0xfeff) {
		return string(data)
	}
	units := make([]uint16, 0, len(data)/2)
	for len(data) >= 2 {
		units = append(units, binary.LittleEndian.Uint16(data))
		data = data[2:]
	}
	return strings.TrimPrefix(string(utf16.Decode(units)), "\ufeff")
}

func powershell(ctx context.Context, commands execx.Runner, script string) (string, error) {
	return output(ctx, commands, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
}
