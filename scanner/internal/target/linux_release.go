//go:build linux

package target

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var runtimeRef = regexp.MustCompile(`^(node|python|go|rust)@[0-9]+\.[0-9]+(\.[0-9]+)?$`)

// ValidRuntimeRef accepts only a built-in tool and a numeric version.
func ValidRuntimeRef(ref string) bool { return runtimeRef.MatchString(ref) }

// CheckLinuxRelease reads os-release as data and requires an exact distro and release.
func CheckLinuxRelease(system fs.FS, distro, release string) error {
	if system == nil {
		system = os.DirFS("/")
	}
	raw, err := fs.ReadFile(system, "etc/os-release")
	if os.IsNotExist(err) {
		raw, err = fs.ReadFile(system, "usr/lib/os-release")
	}
	if err != nil {
		return fmt.Errorf("cannot identify target from os-release: %w", err)
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || (key != "ID" && key != "VERSION_ID") {
			continue
		}
		if strings.HasPrefix(value, "\"") {
			value, err = strconv.Unquote(value)
			if err != nil {
				return fmt.Errorf("invalid %s in os-release", key)
			}
		} else if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
			value = value[1 : len(value)-1]
		}
		fields[key] = value
	}
	if fields["ID"] != distro || fields["VERSION_ID"] != release {
		return fmt.Errorf("target requires %s %s, detected %q %q", distro, release, fields["ID"], fields["VERSION_ID"])
	}
	return nil
}
