//go:build linux

package target

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// BindLinuxDestination fingerprints the machine, account and resolved restore home.
func (report *PreflightReport) BindLinuxDestination(home string) {
	id, err := linuxDestinationID(home)
	if err != nil {
		report.Blockers = append(report.Blockers, err.Error())
		return
	}
	report.DestinationID = id
}

func linuxDestinationID(home string) (string, error) {
	if home == "" {
		return "", errors.New("target home directory is required")
	}
	absolute, err := filepath.Abs(home)
	if err != nil {
		return "", errors.New("cannot resolve target home directory")
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", errors.New("cannot resolve target home directory")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("target home must be an accessible directory")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("cannot identify target home directory")
	}
	machineID, err := os.ReadFile("/etc/machine-id")
	id := strings.TrimSpace(string(machineID))
	if decoded, decodeErr := hex.DecodeString(id); err != nil || decodeErr != nil || len(decoded) != 16 {
		return "", errors.New("cannot identify target machine from machine-id")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%d", id, resolved, stat.Ino, os.Geteuid())))
	return hex.EncodeToString(sum[:]), nil
}
