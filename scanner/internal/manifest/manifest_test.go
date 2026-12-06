package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/dlclark/regexp2"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type ecmaRegexp regexp2.Regexp

func (r *ecmaRegexp) MatchString(value string) bool {
	matched, err := (*regexp2.Regexp)(r).MatchString(value)
	return err == nil && matched
}

func (r *ecmaRegexp) String() string { return (*regexp2.Regexp)(r).String() }

func compileECMARegexp(pattern string) (jsonschema.Regexp, error) {
	compiled, err := regexp2.Compile(pattern, regexp2.ECMAScript)
	if err != nil {
		return nil, err
	}
	return (*ecmaRegexp)(compiled), nil
}

func TestManifestFixturesMatchGoAndJSONSchema(t *testing.T) {
	schema := compileManifestSchema(t)
	for _, test := range []struct {
		path  string
		valid bool
	}{
		{filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "valid", "basic.json"), true},
		{filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "invalid", "unknown-field.json"), false},
		{filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "invalid", "path-traversal.json"), false},
	} {
		data, err := os.ReadFile(test.path)
		if err != nil {
			t.Fatal(err)
		}
		_, goErr := Parse(data)
		instance, jsonErr := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if jsonErr == nil {
			jsonErr = schema.Validate(instance)
		}
		if test.valid && (goErr != nil || jsonErr != nil) {
			t.Errorf("valid fixture %s: Go=%v JSONSchema=%v", test.path, goErr, jsonErr)
		}
		if !test.valid && (goErr == nil || jsonErr == nil) {
			t.Errorf("invalid fixture %s: Go=%v JSONSchema=%v", test.path, goErr, jsonErr)
		}
	}
}

func compileManifestSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	schemaPath, err := filepath.Abs(filepath.Join("..", "..", "..", "schemas", "migration-manifest-v1.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(compileECMARegexp)
	schema, err := compiler.Compile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func TestParseRejectsDuplicateKeysUnknownFieldsTrailingDataAndOversize(t *testing.T) {
	base, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "valid", "basic.json"))
	if err != nil {
		t.Fatal(err)
	}
	duplicateKeys, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "invalid", "duplicate-key.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"duplicate key":   duplicateKeys,
		"unknown field":   bytes.Replace(base, []byte(`"format": "org.omarchysetup.migration",`), []byte(`"unknown": true, "format": "org.omarchysetup.migration",`), 1),
		"trailing data":   append(append([]byte(nil), base...), []byte(` {}`)...),
		"invalid utf-8":   {0xff},
		"oversized input": bytes.Repeat([]byte(" "), MaxManifestBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(data); err == nil {
				t.Fatal("invalid manifest accepted")
			}
		})
	}
}

func TestReadBoundsStreamAndRejectsNilReader(t *testing.T) {
	if _, err := Read(nil); err == nil {
		t.Fatal("nil reader accepted")
	}
	if _, err := Read(strings.NewReader(strings.Repeat(" ", MaxManifestBytes+1))); err == nil {
		t.Fatal("oversized reader accepted")
	}
}

func TestValidationRejectsTamperedDigestAndUnsafePaths(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "valid", "basic.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	badDigest := m
	badDigest.Source.OSVersion = "Windows 12"
	if err := badDigest.Validate(); err == nil {
		t.Fatal("modified manifest passed digest validation")
	}
	for _, name := range []string{"../private", `C:\Users\alice`, `\\server\share`, "a/../../b", "a\x00b"} {
		if validRelativePath(name) {
			t.Errorf("unsafe path accepted: %q", name)
		}
	}
	if !validRelativePath("Documents/notes.txt") || foldPath("Documents/notes.txt") != foldPath("documents/NOTES.txt") {
		t.Fatal("ordinary relative path handling failed")
	}
}

func TestRejectsDuplicateSelectedPathsIgnoringCase(t *testing.T) {
	m, err := fixtureManifest()
	if err != nil {
		t.Fatal(err)
	}
	file := m.Selection.Files[0]
	file.ID = "file:123e4567-e89b-42d3-a456-426614174002"
	file.DisplayPath = "documents/K.TXT"
	m.Selection.Files[0].DisplayPath = "Documents/K.txt"
	m.Selection.Files = append(m.Selection.Files, file)
	if err := Seal(&m); err == nil {
		t.Fatal("case-colliding paths accepted")
	}
}

func TestRejectsDuplicateIDsInvalidReferencesAndPayloadBounds(t *testing.T) {
	newManifest := func(t *testing.T) Manifest {
		t.Helper()
		m, err := fixtureManifest()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	tests := []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"duplicate inventory ID", func(m *Manifest) {
			app := Application{ID: "app:editor", Name: "Editor", Source: "winget", Confidence: "exact-id"}
			m.Inventory.Applications = []Application{app, app}
		}},
		{"unknown selection reference", func(m *Manifest) { m.Selection.Applications = []string{"app:missing"} }},
		{"malformed SHA-256", func(m *Manifest) { m.Selection.Files[0].SHA256 = "abc" }},
		{"file exceeds limit", func(m *Manifest) { m.Selection.Files[0].Size = MaxFileBytes + 1 }},
		{"matching hashes with different sizes", func(m *Manifest) {
			file := m.Selection.Files[0]
			file.ID = StableID("file", "second")
			file.DisplayPath = "Documents/other.txt"
			file.Size++
			m.Selection.Files = append(m.Selection.Files, file)
		}},
		{"aggregate payload exceeds limit", func(m *Manifest) {
			m.Selection.Files = []File{}
			for i := range 5 {
				sum := fmt.Sprintf("%064x", i+1)
				m.Selection.Files = append(m.Selection.Files, File{ID: StableID("file", fmt.Sprint(i)), DisplayPath: fmt.Sprintf("Documents/file%d", i), PayloadID: "sha256:" + sum, Size: 1 << 40, SHA256: sum, Sensitivity: "ordinary"})
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := newManifest(t)
			test.mutate(&m)
			if err := Seal(&m); err == nil {
				t.Fatal("invalid manifest accepted")
			}
		})
	}
}

func TestCanonicalJSONSortsKeysAndUsesCanonicalStringEscapes(t *testing.T) {
	value := map[string]any{"z": json.Number("1"), "a": "<\u2028"}
	got, err := canonicalJSON(nil, value)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "{\"a\":\"<\u2028\",\"z\":1}" {
		t.Fatalf("canonical JSON=%s", got)
	}
}

func TestSealAndDigestAreDeterministic(t *testing.T) {
	m, err := fixtureManifest()
	if err != nil {
		t.Fatal(err)
	}
	first := m.Integrity.ManifestDigest
	if err := Seal(&m); err != nil {
		t.Fatal(err)
	}
	second := m.Integrity.ManifestDigest
	if first != second {
		t.Fatalf("digest changed: %s != %s", first, second)
	}
	serialized, err := Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(serialized); err != nil {
		t.Fatalf("marshaled manifest did not parse: %v", err)
	}
	data, err := Digest(m)
	if err != nil || data != first {
		t.Fatalf("digest=%s err=%v", data, err)
	}
}

func TestLegacyConversionIsExplicitlyLossyAndDoesNotLeakSensitivePaths(t *testing.T) {
	setup := profileSetupFixture()
	style := &profile.Style{Version: 1, Mode: "dark", Bar: "top", Wallpaper: "backgrounds/private-wallpaper.png"}
	plan := &apps.Plan{Version: 1, Choices: []apps.Choice{{App: "vscode", Decision: "install", Route: "code-editor"}}}
	m, err := FromLegacy(setup, style, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Selection.Applications) != 1 || m.Selection.Applications[0] != "app:vscode" || len(m.Selection.DeveloperTools) != 1 || len(m.Selection.Repositories) != 1 {
		t.Fatalf("legacy selections were not mapped: %+v", m.Selection)
	}
	data, err := Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := compileManifestSchema(t).Validate(instance); err != nil {
		t.Fatalf("legacy conversion output rejected by JSON Schema: %v", err)
	}
	for _, secret := range []string{".claude/settings.json", "private-wallpaper.png", "backgrounds/"} {
		if bytes.Contains(data, []byte(secret)) {
			t.Errorf("legacy sensitive or target-specific metadata leaked: %s", secret)
		}
	}
	if len(m.Omissions) < 2 {
		t.Fatalf("expected explicit omissions, got %+v", m.Omissions)
	}
	if m.Inventory.Repositories[0].Dirty != nil || bytes.Contains(data, []byte(`"dirty": false`)) {
		t.Fatal("legacy conversion claimed that an unobserved repository was clean")
	}
}

func TestLegacyApplicationDecisionOverridesProfileSelection(t *testing.T) {
	setup := profileSetupFixture()
	plan := &apps.Plan{Version: 1, Choices: []apps.Choice{{App: "vscode", Decision: "skip"}}}
	m, err := FromLegacy(setup, nil, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Selection.Applications) != 0 {
		t.Fatalf("explicit skip did not override legacy selection: %v", m.Selection.Applications)
	}
}

func TestStableIDAndBundleID(t *testing.T) {
	if StableID("repo", "https://example.invalid/a") != StableID("repo", "https://example.invalid/a") || StableID("repo", "a") == StableID("repo", "b") {
		t.Fatal("stable ID derivation is inconsistent")
	}
	for range 3 {
		id, err := NewBundleID()
		if err != nil || !bundlePattern.MatchString(id) {
			t.Fatalf("bundle ID=%q err=%v", id, err)
		}
	}
}

func fixtureManifest() (Manifest, error) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "valid", "basic.json"))
	if err != nil {
		return Manifest{}, err
	}
	return Parse(data)
}

func profileSetupFixture() profile.Setup {
	return profile.Setup{
		Version: 1, Source: "windows", Hardware: profile.Hardware{GPU: "nvidia", Scale: 1.25},
		Apps: []string{"vscode"}, Runtimes: map[string]string{"go": "1.25.0"},
		Repos: []profile.Repo{{Remote: "https://example.invalid/team/repo.git", Path: "Projects/repo", Auth: "https"}},
		AI:    []profile.AI{{Tool: "claude", Path: ".claude/settings.json"}},
	}
}

func TestParseRejectsInvalidSchemaVersion(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "manifest", "v1", "valid", "basic.json"))
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`"schema_version": 1`), []byte(`"schema_version": 2`), 1)
	if _, err := Parse(data); err == nil {
		t.Fatal("unsupported manifest version accepted")
	}
}

func TestOmissionReasonsAndConfidenceAreClosedEnums(t *testing.T) {
	m, err := fixtureManifest()
	if err != nil {
		t.Fatal(err)
	}
	m.Omissions = []Omission{{Category: "files", Reason: "unreviewed:" + strings.Repeat("x", 4)}}
	if err := Seal(&m); err == nil {
		t.Fatal("arbitrary omission reason accepted")
	}
}
