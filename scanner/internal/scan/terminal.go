package scan

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

var ansiNames = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite"}
var hex = regexp.MustCompile(`^#?[a-fA-F0-9]{6}$`)

func palette(values map[string]string) map[string]string {
	result := map[string]string{}
	for _, key := range []string{"bg", "fg", "accent"} {
		if !hex.MatchString(values[key]) {
			return nil
		}
		result[key] = "#" + strings.TrimPrefix(values[key], "#")
	}
	for i := 0; i < 16; i++ {
		key := fmt.Sprintf("color%d", i)
		if !hex.MatchString(values[key]) {
			return nil
		}
		result[key] = "#" + strings.TrimPrefix(values[key], "#")
	}
	return result
}

type terminalFont struct {
	Face string
	Size float64
}
type terminalProfile struct {
	GUID        string
	Font        terminalFont
	ColorScheme json.RawMessage
}

func windowsTerminal(data []byte, style *profile.Style) bool {
	var settings struct {
		DefaultProfile string
		Profiles       struct {
			Defaults terminalProfile
			List     []terminalProfile
		}
		Schemes []map[string]string
	}
	if json.Unmarshal(jsonc(data), &settings) != nil {
		return false
	}
	selected := settings.Profiles.Defaults
	for _, item := range settings.Profiles.List {
		if item.GUID != settings.DefaultProfile {
			continue
		}
		if item.Font.Face != "" {
			selected.Font.Face = item.Font.Face
		}
		if item.Font.Size != 0 {
			selected.Font.Size = item.Font.Size
		}
		if len(item.ColorScheme) > 0 {
			selected.ColorScheme = item.ColorScheme
		}
		break
	}
	if selected.Font.Face != "" {
		style.Font = selected.Font.Face
	}
	if selected.Font.Size > 0 && selected.Font.Size <= 100 {
		style.FontSize = selected.Font.Size
	}
	var scheme string
	if json.Unmarshal(selected.ColorScheme, &scheme) != nil {
		var schemes map[string]string
		if json.Unmarshal(selected.ColorScheme, &schemes) == nil {
			scheme = schemes[style.Mode]
		}
	}
	for _, item := range settings.Schemes {
		if item["name"] != scheme {
			continue
		}
		values := map[string]string{"bg": item["background"], "fg": item["foreground"], "accent": item["blue"]}
		for i, key := range ansiNames {
			values[fmt.Sprintf("color%d", i)] = item[key]
		}
		style.Palette = palette(values)
		break
	}
	return true
}

func jsonc(data []byte) []byte {
	result := make([]byte, 0, len(data))
	quoted := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if quoted && c == '\\' && i+1 < len(data) {
			result = append(result, c, data[i+1])
			i++
			continue
		}
		if c == '"' {
			quoted = !quoted
		}
		if !quoted && c == '/' && i+1 < len(data) {
			switch data[i+1] {
			case '/':
				for i < len(data) && data[i] != '\n' {
					i++
				}
				result = append(result, '\n')
				continue
			case '*':
				i += 2
				for i+1 < len(data) && (data[i] != '*' || data[i+1] != '/') {
					i++
				}
				i++
				result = append(result, ' ')
				continue
			}
		}
		if !quoted && (c == '}' || c == ']') {
			for j := len(result) - 1; j >= 0; j-- {
				if strings.ContainsRune(" \r\n\t", rune(result[j])) {
					continue
				}
				if result[j] == ',' {
					result[j] = ' '
				}
				break
			}
		}
		result = append(result, c)
	}
	return result
}

func linuxTerminal(data, terminal string, style *profile.Style) {
	values := map[string]string{}
	section := ""
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok && terminal == "kitty" {
			key, value, ok = strings.Cut(line, " ")
		}
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		switch {
		case terminal == "alacritty" && section == "[font.normal]" && key == "family",
			terminal == "kitty" && key == "font_family",
			terminal == "ghostty" && key == "font-family":
			style.Font = value
		case terminal == "alacritty" && section == "[font]" && key == "size",
			terminal == "kitty" && key == "font_size",
			terminal == "ghostty" && key == "font-size":
			if size, err := strconv.ParseFloat(value, 64); err == nil && size > 0 && size <= 100 {
				style.FontSize = size
			}
		case key == "background":
			values["bg"] = value
		case key == "foreground":
			values["fg"] = value
		case key == "palette" && terminal == "ghostty":
			i, color, ok := strings.Cut(value, "=")
			if ok {
				values["color"+strings.TrimSpace(i)] = strings.TrimSpace(color)
			}
		case strings.HasPrefix(key, "color") && terminal == "kitty":
			values[key] = value
		case terminal == "alacritty" && (section == "[colors.normal]" || section == "[colors.bright]"):
			for i, name := range ansiNames[:8] {
				if key == name {
					if section == "[colors.bright]" {
						i += 8
					}
					values[fmt.Sprintf("color%d", i)] = value
					break
				}
			}
		}
	}
	values["accent"] = values["color4"]
	if p := palette(values); p != nil {
		style.Palette = p
	}
}
