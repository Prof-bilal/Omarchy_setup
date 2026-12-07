package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const Directory = "omarchy-setup"
const MaxWallpaper = 32 << 20
const MaxVault = 64 << 20

type Hardware struct {
	GPU   string  `json:"gpu_vendor"`
	Scale float64 `json:"display_scale"`
}
type Repo struct {
	Remote string `json:"remote_url"`
	Path   string `json:"target_rel_path"`
	Branch string `json:"branch"`
	Auth   string `json:"auth_type"`
}
type AI struct {
	Tool string `json:"tool"`
	Path string `json:"rel_path"`
}
type Setup struct {
	Version  int               `json:"schema_version"`
	Source   string            `json:"source_os"`
	Hardware Hardware          `json:"hardware"`
	Apps     []string          `json:"canonical_apps"`
	Runtimes map[string]string `json:"runtimes"`
	Repos    []Repo            `json:"git_repos"`
	AI       []AI              `json:"ai_configs"`
}
type Style struct {
	Version   int               `json:"schema_version"`
	Mode      string            `json:"mode"`
	Wallpaper string            `json:"wallpaper_file,omitempty"`
	Font      string            `json:"font_family,omitempty"`
	FontSize  float64           `json:"font_size,omitempty"`
	Bar       string            `json:"bar_position"`
	Palette   map[string]string `json:"palette,omitempty"`
}

var AIPaths = map[string]string{
	".claude.json": "claude", ".claude/settings.json": "claude",
	".cursor/mcp.json": "cursor", ".vibe/config.toml": "vibe",
}
var token = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,127}$`)
var color = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
var scp = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*@)?[A-Za-z0-9][A-Za-z0-9.-]*:[A-Za-z0-9._/~+-]+$`)
var runtimeVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+(?:\.[0-9]+)?$`)
var ref = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/._+-]*$`)

func SafePath(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00\r\n") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, "-") {
			return false
		}
	}
	return true
}

func RemoteAuth(remote string) string {
	if len(remote) > 2048 || strings.ContainsAny(remote, " \t\r\n\x00\\") {
		return ""
	}
	if !strings.Contains(remote, "://") && scp.MatchString(remote) {
		return "ssh"
	}
	parsed, err := url.Parse(remote)
	if err != nil || parsed.Hostname() == "" || parsed.Path == "" || parsed.Path == "/" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return ""
	}
	if parsed.Scheme == "https" && parsed.User == nil {
		return "https"
	}
	if parsed.Scheme == "ssh" && (parsed.User == nil || token.MatchString(parsed.User.Username())) {
		if parsed.User != nil {
			if _, ok := parsed.User.Password(); ok {
				return ""
			}
		}
		if strings.HasPrefix(parsed.Hostname(), "-") {
			return ""
		}
		return "ssh"
	}
	return ""
}
func (p Setup) Validate() error {
	if p.Version != 1 || (p.Source != "linux" && p.Source != "windows" && p.Source != "darwin") || p.Apps == nil || p.Repos == nil || p.Runtimes == nil || p.AI == nil || !(p.Hardware.Scale >= 1 && p.Hardware.Scale <= 4) {
		return errors.New("invalid setup profile header or display scale")
	}
	switch p.Hardware.GPU {
	case "intel", "amd", "nvidia", "unknown":
	case "apple":
		if p.Source != "darwin" {
			return errors.New("invalid GPU vendor for source OS")
		}
	default:
		return errors.New("invalid GPU vendor")
	}
	for _, app := range p.Apps {
		if !token.MatchString(app) {
			return errors.New("invalid app ID")
		}
	}
	for tool, version := range p.Runtimes {
		switch tool {
		case "node", "python", "go", "rust":
		default:
			return errors.New("unsupported runtime")
		}
		if !runtimeVersion.MatchString(version) {
			return errors.New("invalid runtime version")
		}
	}
	paths := map[string]bool{}
	for _, repo := range p.Repos {
		if !SafePath(repo.Path) || path.Dir(repo.Path) != "Projects" || paths[repo.Path] || RemoteAuth(repo.Remote) != repo.Auth || repo.Auth == "" || (repo.Branch != "" && (!ref.MatchString(repo.Branch) || strings.Contains(repo.Branch, ".."))) {
			return errors.New("invalid repository entry")
		}
		paths[repo.Path] = true
	}
	for _, conf := range p.AI {
		if conf.Tool == "" || AIPaths[conf.Path] != conf.Tool {
			return errors.New("invalid AI config entry")
		}
	}
	return nil
}
func (p Style) Validate() error {
	if p.Version != 1 || (p.Mode != "dark" && p.Mode != "light") || (p.Bar != "top" && p.Bar != "bottom") || !(p.FontSize >= 0 && p.FontSize <= 100) || len(p.Font) > 128 || strings.ContainsAny(p.Font, "\r\n\x00") {
		return errors.New("invalid style profile")
	}
	if p.Wallpaper != "" {
		_, name, ok := strings.Cut(p.Wallpaper, "/")
		if !ok || path.Dir(p.Wallpaper) != "backgrounds" || !SafePath(name) {
			return errors.New("invalid wallpaper path")
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".png", ".jpg", ".jpeg", ".webp":
		default:
			return errors.New("unsupported wallpaper format")
		}
	}
	if p.Palette != nil {
		if len(p.Palette) != 19 || !color.MatchString(p.Palette["bg"]) || !color.MatchString(p.Palette["fg"]) || !color.MatchString(p.Palette["accent"]) {
			return errors.New("invalid palette")
		}
		for i := 0; i < 16; i++ {
			if !color.MatchString(p.Palette[fmt.Sprintf("color%d", i)]) {
				return errors.New("invalid ANSI color")
			}
		}
	}
	return nil
}

func Read(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("invalid file %s", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds limit: %s", name)
	}
	return data, err
}

func Decode[T interface{ Validate() error }](root *os.Root, name string) (*T, error) {
	data, err := Read(root, name, 1<<20)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var result T
	if err := dec.Decode(&result); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, errors.New("unexpected trailing JSON")
	}
	return &result, result.Validate()
}

func WriteJSON(name string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".json-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
