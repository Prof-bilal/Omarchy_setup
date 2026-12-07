package manifest

import "regexp"

const (
	OmarchySingleBootScope = "omarchy-single-boot"
	PacmanNativeSource     = "pacman-native"
	PacmanForeignSource    = "pacman-foreign"
	FlathubSource          = "flatpak-flathub"
	OtherFlatpakSource     = "flatpak-other"
)

var (
	packageName  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9@._+-]{0,127}$`)
	flatpakAppID = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)+\.[a-zA-Z_][a-zA-Z0-9_-]*$`)
)

// ValidPacmanPackage accepts a package name without repository or option syntax.
func ValidPacmanPackage(name string) bool { return packageName.MatchString(name) }

// ValidFlatpakApp accepts a bare app ID without architecture, branch, or remote syntax.
func ValidFlatpakApp(name string) bool { return len(name) <= 255 && flatpakAppID.MatchString(name) }
