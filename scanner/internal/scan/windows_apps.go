package scan

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
)

var errInventorySize = errors.New("WinGet export exceeds 8 MiB")
var errInventoryFormat = errors.New("WinGet export is missing its Sources array")

func ParseWinGet(r io.Reader) ([]apps.Detected, error) {
	var doc struct {
		Sources []struct {
			SourceDetails struct{ Name string }
			Packages      []struct{ PackageIdentifier string }
		}
	}
	data, err := io.ReadAll(io.LimitReader(r, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, errInventorySize
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &doc); err != nil {
		return nil, err
	}
	if doc.Sources == nil {
		return nil, errInventoryFormat
	}
	var detected []apps.Detected
	for _, source := range doc.Sources {
		if !strings.EqualFold(source.SourceDetails.Name, "winget") {
			continue
		}
		for _, pkg := range source.Packages {
			if name := apps.Label(pkg.PackageIdentifier); name != "" && !strings.ContainsAny(name, " \t") {
				detected = append(detected, apps.Detected{ID: "winget:" + name, Name: name})
			}
		}
	}
	return detected, nil
}
