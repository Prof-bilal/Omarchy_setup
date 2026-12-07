package bundle

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
)

// Stage transfers only manifest-referenced data to the installed system.
func Stage(ctx context.Context, source, dest, expectedDigest string) error {
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() {
		return errors.New("invalid source bundle directory")
	}
	inspected, err := Inspect(ctx, source)
	if err != nil {
		return err
	}
	m := inspected.Manifest
	if m.Integrity.ManifestDigest != expectedDigest {
		return payload.ErrDigestMismatch
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("bundle destination already exists or is inaccessible")
	}
	src, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".portable-handoff-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	copied := map[string]bool{}
	for _, file := range m.Selection.Files {
		if copied[file.SHA256] {
			continue
		}
		rel, err := payload.RelBlobPath(file.SHA256)
		if err != nil {
			return err
		}
		if err := payload.RestoreFile(ctx, src, file.SHA256, file.Size, tmp, rel, false); err != nil {
			return err
		}
		copied[file.SHA256] = true
	}
	if sensitive := m.Selection.Sensitive; sensitive.Included {
		if err := stageSensitive(ctx, src, tmp, sensitive.Size); err != nil {
			return err
		}
	}
	data, err := manifest.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), data, 0600); err != nil {
		return err
	}
	if _, err := Inspect(ctx, tmp); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("bundle destination appeared during staging or is inaccessible")
	}
	return os.Rename(tmp, dest)
}

func stageSensitive(ctx context.Context, source *os.Root, dest string, size int64) error {
	in, err := source.Open("sensitive.age")
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(dest, "sensitive.age"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	// CopyN bounds bytes even if the source was replaced after inspection.
	_, copyErr := io.CopyN(out, handoffReader{ctx, in}, size)
	return errors.Join(copyErr, out.Sync(), out.Close())
}

type handoffReader struct {
	ctx context.Context
	io.Reader
}

func (r handoffReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}
