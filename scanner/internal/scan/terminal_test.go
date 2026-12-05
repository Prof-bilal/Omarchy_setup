package scan

import (
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"testing"
)

func TestWindowsTerminalJSONC(t *testing.T) {
	style := profile.Style{Mode: "dark"}
	input := []byte(`{
  // Use defaults for size and override the face.
  "defaultProfile":"repo//profile",
  "profiles":{
   "defaults":{"font":{"face":"Default","size":13}},
   "list":[{"guid":"repo//profile","font":{"face":"Cascadia Code",},},],
  },
 }`)
	if !windowsTerminal(input, &style) || style.Font != "Cascadia Code" || style.FontSize != 13 {
		t.Fatalf("unexpected profile: %+v", style)
	}
}
