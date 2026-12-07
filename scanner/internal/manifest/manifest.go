// Package manifest defines the portable, versioned migration metadata format.
package manifest

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	Format            = "org.omarchysetup.migration"
	SchemaVersion     = 1
	MaxManifestBytes  = 4 << 20
	MaxInventoryItems = 10000
	MaxSelectedFiles  = 20000
	MaxPathBytes      = 4096
	MaxFileBytes      = 1 << 40
	MaxPayloadBytes   = 4 << 40
	MaxScopes         = 64
	MaxOmissions      = 20000
	MaxSensitiveBytes = 64 << 30
)

var (
	idPattern     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}:[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	scopePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	bundlePattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	scpPattern    = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*@)?[A-Za-z0-9][A-Za-z0-9.-]*:[A-Za-z0-9._/~+-]+$`)
)

type Manifest struct {
	Format        string     `json:"format"`
	SchemaVersion int        `json:"schema_version"`
	BundleID      string     `json:"bundle_id"`
	CreatedAt     string     `json:"created_at"`
	Source        Source     `json:"source"`
	Inventory     Inventory  `json:"inventory"`
	Coverage      []Coverage `json:"coverage"`
	Selection     Selection  `json:"selection"`
	Omissions     []Omission `json:"omissions"`
	Integrity     Integrity  `json:"integrity"`
}

type Source struct {
	OS             string   `json:"os"`
	OSVersion      string   `json:"os_version"`
	ScannerVersion string   `json:"scanner_version"`
	Scopes         []string `json:"scopes"`
}

type Inventory struct {
	Hardware       []HardwareFact  `json:"hardware"`
	Applications   []Application   `json:"applications"`
	DeveloperTools []DeveloperTool `json:"developer_tools"`
	Repositories   []Repository    `json:"repositories"`
	Settings       []Setting       `json:"settings"`
}

type Coverage struct {
	Category string `json:"category"`
	Source   string `json:"source"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

type HardwareFact struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	Confidence string `json:"confidence"`
	Source     string `json:"source"`
}

type Application struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Publisher  string `json:"publisher,omitempty"`
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
}

type DeveloperTool struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
}

type Repository struct {
	ID           string `json:"id"`
	Remote       string `json:"remote"`
	RelativePath string `json:"relative_path"`
	Branch       string `json:"branch"`
	Dirty        *bool  `json:"dirty,omitempty"`
	Source       string `json:"source"`
}

type Setting struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
}

type Selection struct {
	Applications   []string         `json:"applications"`
	DeveloperTools []string         `json:"developer_tools"`
	Repositories   []string         `json:"repositories"`
	Files          []File           `json:"files"`
	Settings       []string         `json:"settings"`
	Sensitive      SensitivePayload `json:"sensitive_payload"`
}

type File struct {
	ID          string `json:"id"`
	DisplayPath string `json:"display_path"`
	PayloadID   string `json:"payload_id"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Sensitivity string `json:"sensitivity"`
}

type SensitivePayload struct {
	Included  bool   `json:"included"`
	PayloadID string `json:"payload_id,omitempty"`
	Size      int64  `json:"size,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
}

type Omission struct {
	Category string `json:"category"`
	ItemID   string `json:"item_id,omitempty"`
	Reason   string `json:"reason"`
}

type Integrity struct {
	Algorithm      string `json:"algorithm"`
	ManifestDigest string `json:"manifest_digest,omitempty"`
	PayloadCount   int    `json:"payload_count"`
	Verified       bool   `json:"verified"`
}

// NewBundleID returns a random RFC 4122 UUIDv4 without an external dependency.
func NewBundleID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16]), nil
}

// StableID creates a deterministic, opaque ID from a namespace and identity.
func StableID(namespace, identity string) string {
	sum := sha256.Sum256([]byte(identity))
	return namespace + ":" + hex.EncodeToString(sum[:])
}

// Seal sets the payload count and digest. The caller must set Verified only
// after verifying each payload object.
func Seal(m *Manifest) error {
	if m == nil {
		return errors.New("manifest is required")
	}
	m.Integrity.Algorithm = "sha256"
	m.Integrity.PayloadCount = payloadCount(*m)
	m.Integrity.ManifestDigest = ""
	digest, err := Digest(*m)
	if err != nil {
		return err
	}
	m.Integrity.ManifestDigest = digest
	return m.Validate()
}

// Digest hashes RFC 8785-style canonical JSON with manifest_digest omitted.
func Digest(m Manifest) (string, error) {
	m.Integrity.ManifestDigest = ""
	data, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	canonical, err := canonicalJSON(nil, value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func canonicalJSON(dst []byte, value any) ([]byte, error) {
	switch value := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case bool:
		return strconv.AppendBool(dst, value), nil
	case string:
		return appendCanonicalString(dst, value), nil
	case json.Number:
		number, err := strconv.ParseInt(string(value), 10, 64)
		if err != nil {
			return nil, errors.New("canonical manifest numbers must be signed integers")
		}
		return strconv.AppendInt(dst, number, 10), nil
	case []any:
		dst = append(dst, '[')
		for i, item := range value {
			if i > 0 {
				dst = append(dst, ',')
			}
			var err error
			dst, err = canonicalJSON(dst, item)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, ']'), nil
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys) // Manifest property names are fixed ASCII tokens.
		dst = append(dst, '{')
		for i, key := range keys {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = appendCanonicalString(dst, key)
			dst = append(dst, ':')
			var err error
			dst, err = canonicalJSON(dst, value[key])
			if err != nil {
				return nil, err
			}
		}
		return append(dst, '}'), nil
	default:
		return nil, fmt.Errorf("unsupported canonical JSON value %T", value)
	}
}

func appendCanonicalString(dst []byte, value string) []byte {
	dst = append(dst, '"')
	for _, r := range value {
		switch r {
		case '"', '\\':
			dst = append(dst, '\\', byte(r))
		case '\b':
			dst = append(dst, `\b`...)
		case '\t':
			dst = append(dst, `\t`...)
		case '\n':
			dst = append(dst, `\n`...)
		case '\f':
			dst = append(dst, `\f`...)
		case '\r':
			dst = append(dst, `\r`...)
		default:
			if r < 0x20 {
				dst = append(dst, `\u00`...)
				dst = append(dst, "0123456789abcdef"[byte(r)>>4], "0123456789abcdef"[byte(r)&0xf])
			} else {
				dst = append(dst, string(r)...)
			}
		}
	}
	return append(dst, '"')
}

func Marshal(m Manifest) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(m, "", "  ")
}

// Parse accepts only bounded, UTF-8 JSON with no duplicate keys or unknown fields.
func Parse(data []byte) (Manifest, error) {
	var m Manifest
	if len(data) == 0 || len(data) > MaxManifestBytes {
		return m, errors.New("manifest size is outside the allowed range")
	}
	if !utf8.Valid(data) {
		return m, errors.New("manifest is not valid UTF-8")
	}
	if err := rejectDuplicateKeys(data); err != nil {
		return m, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return m, errors.New("manifest contains trailing JSON")
	}
	return m, m.Validate()
}

func Read(r io.Reader) (Manifest, error) {
	if r == nil {
		return Manifest{}, errors.New("manifest reader is required")
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxManifestBytes+1))
	if err != nil {
		return Manifest{}, err
	}
	return Parse(data)
}

func (m Manifest) Validate() error {
	if m.Format != Format || m.SchemaVersion != SchemaVersion || !bundlePattern.MatchString(m.BundleID) {
		return errors.New("invalid manifest header")
	}
	created, err := time.Parse(time.RFC3339Nano, m.CreatedAt)
	if err != nil || created.Location() != time.UTC || created.UTC().Format(time.RFC3339Nano) != m.CreatedAt {
		return errors.New("created_at must be a canonical UTC RFC3339 timestamp")
	}
	if m.Source.OS != "windows" && m.Source.OS != "linux" && m.Source.OS != "darwin" {
		return errors.New("unsupported source OS")
	}
	if !safeText(m.Source.OSVersion, 128, true) || !safeToken(m.Source.ScannerVersion) || m.Source.Scopes == nil || len(m.Source.Scopes) > MaxScopes {
		return errors.New("invalid source metadata")
	}
	seenScopes := map[string]bool{}
	for _, scope := range m.Source.Scopes {
		if !scopePattern.MatchString(scope) || seenScopes[strings.ToLower(scope)] {
			return errors.New("invalid or duplicate source scope")
		}
		seenScopes[strings.ToLower(scope)] = true
	}
	if m.Inventory.Hardware == nil || m.Inventory.Applications == nil || m.Inventory.DeveloperTools == nil || m.Inventory.Repositories == nil || m.Inventory.Settings == nil || m.Coverage == nil || m.Selection.Applications == nil || m.Selection.DeveloperTools == nil || m.Selection.Repositories == nil || m.Selection.Files == nil || m.Selection.Settings == nil || m.Omissions == nil {
		return errors.New("manifest collections must be arrays, not null")
	}
	if len(m.Inventory.Hardware) > MaxInventoryItems || len(m.Inventory.Applications) > MaxInventoryItems || len(m.Inventory.DeveloperTools) > MaxInventoryItems || len(m.Inventory.Repositories) > MaxInventoryItems || len(m.Inventory.Settings) > MaxInventoryItems || len(m.Coverage) > MaxInventoryItems || len(m.Selection.Files) > MaxSelectedFiles || len(m.Omissions) > MaxOmissions {
		return errors.New("manifest item limit exceeded")
	}
	covered := map[string]bool{}
	coverageSources := map[string]bool{}
	for _, item := range m.Coverage {
		key := item.Category + "\x00" + item.Source
		if !validCategory(item.Category) || !safeToken(item.Source) || !validCoverageStatus(item.Status) || !validCoverageReason(item.Reason) || coverageSources[key] {
			return errors.New("invalid or duplicate coverage record")
		}
		coverageSources[key] = true
		covered[item.Category] = true
	}
	for _, category := range []string{"hardware", "applications", "developer-tools", "repositories", "files", "settings", "sensitive"} {
		if !covered[category] {
			return fmt.Errorf("coverage is missing category %s", category)
		}
	}
	ids := map[string]bool{}
	register := func(id, prefix string) error {
		if !strings.HasPrefix(id, prefix) || !idPattern.MatchString(id) || ids[id] {
			return fmt.Errorf("invalid or duplicate ID: %s", id)
		}
		ids[id] = true
		return nil
	}
	for _, fact := range m.Inventory.Hardware {
		if err := register(fact.ID, "hardware:"); err != nil || !safeToken(fact.Kind) || !safeText(fact.Value, 512, false) || !validConfidence(fact.Confidence) || !safeToken(fact.Source) {
			return errors.New("invalid hardware inventory item")
		}
	}
	apps := map[string]bool{}
	for _, app := range m.Inventory.Applications {
		if err := register(app.ID, "app:"); err != nil || !safeText(app.Name, 256, false) || !safeText(app.Publisher, 256, true) || !safeToken(app.Source) || !validConfidence(app.Confidence) {
			return errors.New("invalid application inventory item")
		}
		apps[app.ID] = true
	}
	tools := map[string]bool{}
	for _, tool := range m.Inventory.DeveloperTools {
		if err := register(tool.ID, "runtime:"); err != nil || !safeText(tool.Name, 128, false) || !safeText(tool.Version, 128, false) || !safeToken(tool.Source) || !validConfidence(tool.Confidence) {
			return errors.New("invalid developer tool inventory item")
		}
		tools[tool.ID] = true
	}
	for _, repo := range m.Inventory.Repositories {
		if err := register(repo.ID, "repo:"); err != nil || !validRemote(repo.Remote) || !validRelativePath(repo.RelativePath) || !validBranch(repo.Branch) || !safeToken(repo.Source) {
			return errors.New("invalid repository inventory item")
		}
	}
	settings := map[string]bool{}
	for _, setting := range m.Inventory.Settings {
		if err := register(setting.ID, "setting:"); err != nil || !safeText(setting.Name, 256, false) || !safeToken(setting.Source) || !validConfidence(setting.Confidence) {
			return errors.New("invalid setting inventory item")
		}
		settings[setting.ID] = true
	}
	selectedApps := map[string]bool{}
	for _, id := range m.Selection.Applications {
		if !apps[id] || selectedApps[id] {
			return errors.New("selected application is missing or duplicated")
		}
		selectedApps[id] = true
	}
	selectedTools := map[string]bool{}
	for _, id := range m.Selection.DeveloperTools {
		if !tools[id] || selectedTools[id] {
			return errors.New("selected developer tool is missing or duplicated")
		}
		selectedTools[id] = true
	}
	repositories := map[string]bool{}
	for _, repo := range m.Inventory.Repositories {
		repositories[repo.ID] = true
	}
	selectedRepos := map[string]bool{}
	for _, id := range m.Selection.Repositories {
		if !repositories[id] || selectedRepos[id] {
			return errors.New("selected repository is missing or duplicated")
		}
		selectedRepos[id] = true
	}
	selectedSettings := map[string]bool{}
	for _, id := range m.Selection.Settings {
		if !settings[id] || selectedSettings[id] {
			return errors.New("selected setting is missing or duplicated")
		}
		selectedSettings[id] = true
	}
	paths := map[string]bool{}
	files := map[string]int64{}
	var total int64
	for _, file := range m.Selection.Files {
		if err := register(file.ID, "file:"); err != nil || !validRelativePath(file.DisplayPath) || len(file.DisplayPath) > MaxPathBytes || file.Sensitivity != "ordinary" || file.Size < 0 || file.Size > MaxFileBytes || !sha256Pattern.MatchString(file.SHA256) || file.PayloadID != "sha256:"+file.SHA256 {
			return errors.New("invalid selected file metadata")
		}
		folded := foldPath(file.DisplayPath)
		if paths[folded] {
			return errors.New("duplicate or case-colliding selected paths")
		}
		paths[folded] = true
		if size, exists := files[file.SHA256]; exists && size != file.Size {
			return errors.New("matching payload digests have inconsistent sizes")
		}
		files[file.SHA256] = file.Size
		if total > MaxPayloadBytes-file.Size {
			return errors.New("selected payload size limit exceeded")
		}
		total += file.Size
	}
	if m.Selection.Sensitive.Included {
		if m.Selection.Sensitive.PayloadID != "sensitive" || m.Selection.Sensitive.Size < 1 || m.Selection.Sensitive.Size > MaxSensitiveBytes || !sha256Pattern.MatchString(m.Selection.Sensitive.SHA256) {
			return errors.New("invalid sensitive payload reference")
		}
	} else if m.Selection.Sensitive.PayloadID != "" || m.Selection.Sensitive.Size != 0 || m.Selection.Sensitive.SHA256 != "" {
		return errors.New("excluded sensitive payload contains metadata")
	}
	if len(m.Omissions) > 0 {
		for _, omission := range m.Omissions {
			if !validCategory(omission.Category) || !validOmissionReason(omission.Reason) || (omission.ItemID != "" && !idPattern.MatchString(omission.ItemID)) {
				return errors.New("invalid omission entry")
			}
		}
	}
	if m.Integrity.Algorithm != "sha256" || !m.Integrity.Verified || m.Integrity.PayloadCount != len(files)+boolInt(m.Selection.Sensitive.Included) || !sha256Pattern.MatchString(m.Integrity.ManifestDigest) {
		return errors.New("invalid or unverified manifest integrity metadata")
	}
	digest, err := Digest(m)
	if err != nil || digest != m.Integrity.ManifestDigest {
		return errors.New("manifest digest mismatch")
	}
	return nil
}

func payloadCount(m Manifest) int {
	files := map[string]bool{}
	for _, file := range m.Selection.Files {
		files[file.SHA256] = true
	}
	return len(files) + boolInt(m.Selection.Sensitive.Included)
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func validConfidence(value string) bool {
	switch value {
	case "observed", "exact-id", "publisher-name", "version-detected", "inferred", "unknown":
		return true
	default:
		return false
	}
}

func validCategory(value string) bool {
	switch value {
	case "hardware", "applications", "developer-tools", "repositories", "files", "settings", "sensitive":
		return true
	default:
		return false
	}
}

func validCoverageStatus(value string) bool {
	switch value {
	case "complete", "partial", "unavailable", "unknown":
		return true
	default:
		return false
	}
}

func validCoverageReason(value string) bool {
	switch value {
	case "none", "source-restricted", "access-denied", "unsupported", "legacy-scope", "not-scanned", "cloud-only", "too-large":
		return true
	default:
		return false
	}
}

func validOmissionReason(value string) bool {
	switch value {
	case "inaccessible", "excluded-by-policy", "cloud-only", "unsupported", "too-large", "changed-during-read", "skipped-by-user", "legacy-target-specific", "legacy-sensitive-content-not-included":
		return true
	default:
		return false
	}
}

func safeToken(value string) bool {
	return len(value) > 0 && len(value) <= 128 && scopePattern.MatchString(value)
}

func safeText(value string, limit int, emptyOK bool) bool {
	if len(value) > limit || (!emptyOK && value == "") || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == '\u007f' {
			return false
		}
	}
	return true
}

func validRelativePath(value string) bool {
	if value == "" || len(value) > MaxPathBytes || !utf8.ValidString(value) || strings.ContainsAny(value, "\\:\x00") || strings.HasPrefix(value, "/") || !fs.ValidPath(value) || path.Clean(value) != value {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == '\u007f' {
			return false
		}
	}
	return value != "." && !strings.HasPrefix(value, "../")
}

func foldPath(value string) string {
	var folded strings.Builder
	for _, r := range value {
		lowest := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < lowest {
				lowest = next
			}
		}
		folded.WriteRune(lowest)
	}
	return folded.String()
}

func validRemote(value string) bool {
	if len(value) == 0 || len(value) > 2048 || strings.ContainsAny(value, " \t\r\n\x00\\") {
		return false
	}
	if !strings.Contains(value, "://") {
		match := scpPattern.FindStringSubmatch(value)
		return match != nil && (match[1] == "" || strings.TrimSuffix(match[1], "@") == "git")
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "ssh") || parsed.Hostname() == "" || parsed.Path == "" || parsed.Path == "/" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || strings.HasPrefix(parsed.Hostname(), "-") {
		return false
	}
	if parsed.User != nil {
		if _, hasPassword := parsed.User.Password(); hasPassword {
			return false
		}
		if parsed.User.Username() != "git" {
			return false
		}
	}
	return true
}

func validBranch(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 256 || strings.HasPrefix(value, "-") || strings.HasPrefix(value, "/") || strings.HasSuffix(value, "/") || strings.HasSuffix(value, ".") || strings.Contains(value, "..") || strings.Contains(value, "//") || strings.Contains(value, "@{") || value == "@" {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	if strings.ContainsAny(value, " ~^:?*[\\") {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == '\u007f' {
			return false
		}
	}
	return true
}

func rejectDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := scanJSONValue(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("manifest contains trailing JSON")
	}
	return nil
}

func scanJSONValue(dec *json.Decoder, depth int) error {
	if depth > 64 {
		return errors.New("manifest nesting limit exceeded")
	}
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		keys := map[string]bool{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok || keys[key] {
				return errors.New("manifest contains duplicate object keys")
			}
			keys[key] = true
			if err := scanJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	case '[':
		for dec.More() {
			if err := scanJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	default:
		return errors.New("invalid JSON delimiter")
	}
}
