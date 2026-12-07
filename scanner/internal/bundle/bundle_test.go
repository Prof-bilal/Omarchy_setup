package bundle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/filelock"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
)

func baseTestManifest() manifest.Manifest {
	return manifest.Manifest{
		Format:        manifest.Format,
		SchemaVersion: manifest.SchemaVersion,
		Source: manifest.Source{
			OS:             "linux",
			OSVersion:      "Arch",
			ScannerVersion: "test-1.0",
			Scopes:         []string{"local"},
		},
		Inventory: manifest.Inventory{
			Hardware:       []manifest.HardwareFact{},
			Applications:   []manifest.Application{},
			DeveloperTools: []manifest.DeveloperTool{},
			Repositories:   []manifest.Repository{},
			Settings:       []manifest.Setting{},
		},
		Coverage: []manifest.Coverage{
			{Category: "hardware", Source: "local", Status: "complete", Reason: "none"},
			{Category: "applications", Source: "local", Status: "complete", Reason: "none"},
			{Category: "developer-tools", Source: "local", Status: "complete", Reason: "none"},
			{Category: "repositories", Source: "local", Status: "complete", Reason: "none"},
			{Category: "files", Source: "local", Status: "complete", Reason: "none"},
			{Category: "settings", Source: "local", Status: "complete", Reason: "none"},
			{Category: "sensitive", Source: "local", Status: "complete", Reason: "none"},
		},
		Selection: manifest.Selection{
			Applications:   []string{},
			DeveloperTools: []string{},
			Repositories:   []string{},
			Files:          []manifest.File{},
			Settings:       []string{},
		},
		Omissions: []manifest.Omission{},
		Integrity: manifest.Integrity{Algorithm: "sha256"},
	}
}

func TestEndToEndExportInspectRestoreAndTamperRejection(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	restoreDir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(srcDir, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "docs", "readme.md"), []byte("# Omarchy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "docs", "dup.md"), []byte("# Omarchy"), 0600); err != nil {
		t.Fatal(err)
	}

	res, err := Export(context.Background(), ExportRequest{
		OutputDir:    outDir,
		SourceRoot:   srcDir,
		RelPaths:     []string{"docs/readme.md", "docs/dup.md", "missing.txt"},
		Policy:       selection.DefaultPolicy(),
		BaseManifest: baseTestManifest(),
		VaultEntries: []vault.Entry{
			{Name: "gitconfig", Data: []byte("[user]\n\tname = Test\n")},
		},
		VaultPassphrase: "correct horse battery staple",
	})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	if !res.Manifest.Integrity.Verified || res.Manifest.Integrity.PayloadCount != 2 {
		t.Fatalf("unexpected integrity: %+v", res.Manifest.Integrity)
	}

	// Inspect must succeed on valid bundle.
	inspected, err := Inspect(context.Background(), res.Directory)
	if err != nil || !inspected.Verified {
		t.Fatalf("Inspect failed: %v", err)
	}
	staged := filepath.Join(t.TempDir(), Directory)
	if err := Stage(context.Background(), res.Directory, staged, "different-digest"); !errors.Is(err, payload.ErrDigestMismatch) {
		t.Fatalf("expected digest mismatch when staging, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(res.Directory, "unreferenced"), []byte("outside manifest"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Stage(context.Background(), res.Directory, staged, inspected.Manifest.Integrity.ManifestDigest); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), staged); err != nil {
		t.Fatalf("staged bundle failed verification: %v", err)
	}
	if _, err := os.Stat(filepath.Join(staged, "unreferenced")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging copied an unreferenced file: %v", err)
	}

	// Restore verified files from the staged copy.
	bundleRoot, err := os.OpenRoot(staged)
	if err != nil {
		t.Fatal(err)
	}
	defer bundleRoot.Close()
	for _, f := range inspected.Manifest.Selection.Files {
		if err := payload.RestoreFile(context.Background(), bundleRoot, f.SHA256, f.Size, restoreDir, f.DisplayPath, false); err != nil {
			t.Fatalf("RestoreFile(%s) failed: %v", f.DisplayPath, err)
		}
	}
	got, err := os.ReadFile(filepath.Join(restoreDir, "docs", "readme.md"))
	if err != nil || string(got) != "# Omarchy" {
		t.Fatalf("restored content mismatch: %q, err=%v", got, err)
	}

	// Tamper with a blob and verify Inspect rejects it.
	relBlob, _ := payload.RelBlobPath(inspected.Manifest.Selection.Files[0].SHA256)
	if err := os.WriteFile(filepath.Join(res.Directory, filepath.FromSlash(relBlob)), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), res.Directory); !errors.Is(err, payload.ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch after tamper, got %v", err)
	}
}

func TestJournalRejectsMismatchAndCanceledResume(t *testing.T) {
	dir := t.TempDir()
	digest := ComputeSelectionDigest("/home/user", []string{"a.txt"})
	if err := WriteJournal(dir, Journal{
		OperationID:  "op-1",
		BundleID:     "b-1",
		SourceDigest: digest,
		Status:       "in_progress",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadJournal(dir, "different-digest"); err == nil {
		t.Fatal("expected error on digest mismatch")
	}
	if err := WriteJournal(dir, Journal{
		OperationID:  "op-1",
		BundleID:     "b-1",
		SourceDigest: digest,
		Status:       "canceled",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadJournal(dir, digest); err == nil {
		t.Fatal("expected error on canceled journal")
	}
}

func TestInspectRejectsIncompleteOrMismatchedPublication(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	res, err := Export(ctx, ExportRequest{OutputDir: out, BaseManifest: baseTestManifest()})
	if err != nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(res.Directory, ComputeSelectionDigest("", nil))
	if err != nil {
		t.Fatal(err)
	}
	if j.ManifestDigest != res.Manifest.Integrity.ManifestDigest || j.StageDir != "" {
		t.Fatalf("unexpected completed journal: %+v", j)
	}
	j.Status = "in_progress"
	if err := WriteJournal(res.Directory, j); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(ctx, res.Directory); err == nil {
		t.Fatal("accepted incomplete publication")
	}
	j.Status = "completed"
	j.ManifestDigest = "wrong-digest"
	if err := WriteJournal(res.Directory, j); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(ctx, res.Directory); err == nil {
		t.Fatal("accepted a journal for a different manifest")
	}
}

func TestExportRejectsDirectoryChangesAfterPreflight(t *testing.T) {
	ctx := context.Background()
	src, out := t.TempDir(), t.TempDir()
	docs := filepath.Join(src, "Documents")
	if err := os.Mkdir(docs, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "first.txt"), []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := []string{"Documents"}
	policy := selection.DefaultPolicy()
	selected, err := selection.Build(ctx, src, paths, policy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "new.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	req := ExportRequest{OutputDir: out, SourceRoot: src, RelPaths: paths, Policy: policy,
		BaseManifest: baseTestManifest(), ExpectedFiles: &selected}
	if _, err := Export(ctx, req); err == nil {
		t.Fatal("export accepted files added after preflight")
	}
	if _, err := os.Lstat(filepath.Join(out, Directory)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed preflight left a published bundle: %v", err)
	}
	selected, err = selection.Build(ctx, src, paths, policy)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Export(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Inspect(ctx, result.Directory)
	if err != nil || len(verified.Manifest.Selection.Files) != 2 {
		t.Fatalf("directory payload verification returned %+v, %v", verified, err)
	}
}

func TestResumeReusesVerifiedBlobsAndRejectsChangedOrCorruptInput(t *testing.T) {
	ctx := context.Background()
	src, out := t.TempDir(), t.TempDir()
	for _, name := range []string{"first.txt", "second.txt"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	req := ExportRequest{
		OutputDir: out, SourceRoot: src, RelPaths: []string{"first.txt", "second.txt"},
		BaseManifest: baseTestManifest(),
		VaultEntries: []vault.Entry{{Name: "gitconfig", Data: []byte("[user]\n\tname = Test\n")}},
	}
	if _, err := Export(ctx, req); err == nil {
		t.Fatal("expected export to stop before encrypting the vault")
	}
	stages, err := filepath.Glob(filepath.Join(out, stagePrefix+"*"))
	if err != nil || len(stages) != 1 {
		t.Fatalf("pending directories %v: %v", stages, err)
	}
	stage := stages[0]
	if _, err := Inspect(ctx, stage); err == nil {
		t.Fatal("pending export was accepted")
	}
	req.Resume = filepath.Base(stage)
	req.VaultPassphrase = "fixture passphrase"
	original := req.RelPaths
	req.RelPaths = []string{"first.txt"}
	if _, err := Export(ctx, req); err == nil {
		t.Fatal("resumed with a different selection")
	}
	req.RelPaths = original

	blobs, err := filepath.Glob(filepath.Join(stage, "payload", "sha256", "*", "*"))
	if err != nil || len(blobs) != 2 {
		t.Fatalf("staged blobs %v: %v", blobs, err)
	}
	originalBytes, err := os.ReadFile(blobs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blobs[0], make([]byte, len(originalBytes)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Export(ctx, req); !errors.Is(err, payload.ErrDigestMismatch) {
		t.Fatalf("expected corrupt staged blob error, got %v", err)
	}
	if err := os.WriteFile(blobs[0], originalBytes, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(blobs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(blobs[1]); err != nil {
		t.Fatal(err)
	}
	res, err := Export(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(stage, blobs[0])
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(filepath.Join(res.Directory, rel))
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("existing valid blob was not reused: %v", err)
	}
	inspected, err := Inspect(ctx, res.Directory)
	if err != nil || len(inspected.Manifest.Selection.Files) != 2 || !inspected.Manifest.Selection.Sensitive.Included {
		t.Fatalf("resumed bundle did not verify: %+v %v", inspected, err)
	}
}

func TestExportRejectsConcurrentWriter(t *testing.T) {
	out := t.TempDir()
	lock, err := os.OpenFile(filepath.Join(out, ".migration-bundle.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := filelock.TryExclusive(lock); err != nil {
		t.Fatal(err)
	}
	req := ExportRequest{OutputDir: out, BaseManifest: baseTestManifest()}
	if _, err := Export(context.Background(), req); err == nil {
		t.Fatal("export acquired an already held destination lock")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Export(context.Background(), req); err != nil {
		t.Fatalf("export could not acquire released lock: %v", err)
	}
}
