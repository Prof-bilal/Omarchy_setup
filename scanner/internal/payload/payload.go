// Package payload streams, deduplicates, verifies, and restores content-addressed blobs.
package payload

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

const streamBufSize = 64 * 1024

var (
	// ErrChangedDuringRead indicates the source file mutated while being streamed.
	ErrChangedDuringRead = errors.New("file changed during read")
	// ErrDigestMismatch indicates a blob's SHA-256 or size did not match the manifest.
	ErrDigestMismatch   = errors.New("payload digest or size mismatch")
	ErrCloudPlaceholder = errors.New("cloud-only file")
)

// BlobInfo describes a verified content-addressed payload object.
type BlobInfo struct {
	PayloadID string
	SHA256    string
	Size      int64
}

// RelBlobPath returns the canonical relative path inside a bundle for sha256Hex.
func RelBlobPath(sha256Hex string) (string, error) {
	if _, err := hex.DecodeString(sha256Hex); err != nil || len(sha256Hex) != 64 || sha256Hex != strings.ToLower(sha256Hex) {
		return "", errors.New("invalid sha256 digest")
	}
	return filepath.ToSlash(filepath.Join("payload", "sha256", sha256Hex[:2], sha256Hex)), nil
}

// WriteFromRoot streams relPath from srcRoot into bundleDir/payload/sha256/<prefix>/<hash>.
func WriteFromRoot(ctx context.Context, srcRoot *os.Root, relPath string, expectedSize int64, expectedModTime time.Time, bundleDir string) (BlobInfo, error) {
	if err := ctx.Err(); err != nil {
		return BlobInfo{}, err
	}
	tmpDir := filepath.Join(bundleDir, "payload", "sha256")
	if err := os.MkdirAll(tmpDir, 0700); err != nil {
		return BlobInfo{}, err
	}
	tmp, err := os.CreateTemp(tmpDir, ".blob-*")
	if err != nil {
		return BlobInfo{}, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	defer tmp.Close()
	blob, err := readSource(ctx, srcRoot, relPath, expectedSize, expectedModTime, tmp)
	if err != nil {
		return BlobInfo{}, err
	}
	if err := tmp.Sync(); err != nil {
		return BlobInfo{}, err
	}
	if err := tmp.Close(); err != nil {
		return BlobInfo{}, err
	}
	relBlob, err := RelBlobPath(blob.SHA256)
	if err != nil {
		return BlobInfo{}, err
	}
	destPath := filepath.Join(bundleDir, filepath.FromSlash(relBlob))
	if err := os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
		return BlobInfo{}, err
	}
	if existing, statErr := os.Lstat(destPath); statErr == nil {
		if existing.Mode().IsRegular() && existing.Size() == blob.Size {
			return blob, nil
		}
		return BlobInfo{}, fmt.Errorf("existing blob size or type mismatch for %s", blob.SHA256)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return BlobInfo{}, err
	}
	return blob, nil
}

// ResumeFromRoot reuses a verified staged blob only when the current source bytes match it.
func ResumeFromRoot(ctx context.Context, srcRoot *os.Root, relPath string, expectedSize int64, expectedModTime time.Time, stage *os.Root) (BlobInfo, error) {
	blob, err := readSource(ctx, srcRoot, relPath, expectedSize, expectedModTime, io.Discard)
	if err != nil {
		return BlobInfo{}, err
	}
	err = VerifyBlob(ctx, stage, blob.SHA256, blob.Size)
	return blob, err
}

func readSource(ctx context.Context, srcRoot *os.Root, relPath string, expectedSize int64, expectedModTime time.Time, dst io.Writer) (BlobInfo, error) {
	before, err := srcRoot.Lstat(filepath.FromSlash(relPath))
	if err != nil {
		return BlobInfo{}, err
	}
	if IsCloudPlaceholder(before) {
		return BlobInfo{}, ErrCloudPlaceholder
	}
	if before.Mode()&os.ModeSymlink != 0 || !before.Mode().IsRegular() {
		return BlobInfo{}, errors.New("unsupported non-regular file")
	}
	if before.Size() != expectedSize {
		return BlobInfo{}, ErrChangedDuringRead
	}

	in, err := srcRoot.Open(filepath.FromSlash(relPath))
	if err != nil {
		return BlobInfo{}, err
	}
	defer in.Close()
	opened, err := in.Stat()
	if err != nil {
		return BlobInfo{}, err
	}
	if !os.SameFile(before, opened) {
		return BlobInfo{}, ErrChangedDuringRead
	}

	hasher := sha256.New()
	mw := io.MultiWriter(dst, hasher)
	buf := make([]byte, streamBufSize)
	written, err := copyWithContext(ctx, mw, io.LimitReader(in, expectedSize+1), buf)
	if err != nil {
		return BlobInfo{}, err
	}
	after, err := srcRoot.Lstat(filepath.FromSlash(relPath))
	if err != nil {
		return BlobInfo{}, err
	}
	if !os.SameFile(before, after) || written != expectedSize || after.Size() != expectedSize || (!expectedModTime.IsZero() && !after.ModTime().Equal(expectedModTime)) {
		return BlobInfo{}, ErrChangedDuringRead
	}

	sum := hex.EncodeToString(hasher.Sum(nil))
	return BlobInfo{
		PayloadID: "sha256:" + sum,
		SHA256:    sum,
		Size:      written,
	}, nil
}

// VerifyBlob reads back the stored blob in bundleRoot and verifies size and SHA-256.
func VerifyBlob(ctx context.Context, bundleRoot *os.Root, sha256Hex string, expectedSize int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	relBlob, err := RelBlobPath(sha256Hex)
	if err != nil {
		return err
	}
	f, err := bundleRoot.Open(filepath.FromSlash(relBlob))
	if err != nil {
		return err
	}
	defer f.Close()

	return VerifyReader(ctx, f, sha256Hex, expectedSize)
}

// VerifyReader hashes at most the declared size plus one byte.
func VerifyReader(ctx context.Context, r io.Reader, sha256Hex string, expectedSize int64) error {
	if expectedSize < 0 || expectedSize == int64(^uint64(0)>>1) {
		return ErrDigestMismatch
	}
	hasher := sha256.New()
	buf := make([]byte, streamBufSize)
	n, err := copyWithContext(ctx, hasher, io.LimitReader(r, expectedSize+1), buf)
	if err != nil {
		return err
	}
	if n != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != sha256Hex {
		return ErrDigestMismatch
	}
	return nil
}

// RestoreFile verifies and streams a blob into targetRoot/relPath without overwriting unless allowed.
func RestoreFile(ctx context.Context, bundleRoot *os.Root, sha256Hex string, expectedSize int64, targetDir string, relPath string, overwrite bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	relBlob, err := RelBlobPath(sha256Hex)
	if err != nil {
		return err
	}
	if !profile.SafePath(relPath) || !filepath.IsLocal(filepath.FromSlash(relPath)) {
		return errors.New("unsafe restore path")
	}
	destPath := filepath.FromSlash(relPath)
	targetRoot, err := os.OpenRoot(targetDir)
	if err != nil {
		return err
	}
	defer targetRoot.Close()

	if !overwrite {
		info, err := targetRoot.Lstat(destPath)
		if err == nil {
			if err := checkExistingRestore(ctx, targetRoot, destPath, info, sha256Hex, expectedSize); err != nil {
				return err
			}
			return VerifyBlob(ctx, bundleRoot, sha256Hex, expectedSize)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	if err := targetRoot.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
		return err
	}
	in, err := bundleRoot.Open(filepath.FromSlash(relBlob))
	if err != nil {
		return err
	}
	defer in.Close()

	tmpPath := filepath.Join(filepath.Dir(destPath), ".restore-"+rand.Text())
	tmp, err := targetRoot.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		_ = tmp.Close()
		_ = targetRoot.Remove(tmpPath)
	}()

	hasher := sha256.New()
	mw := io.MultiWriter(tmp, hasher)
	buf := make([]byte, streamBufSize)
	if expectedSize < 0 || expectedSize == int64(^uint64(0)>>1) {
		return ErrDigestMismatch
	}
	n, err := copyWithContext(ctx, mw, io.LimitReader(in, expectedSize+1), buf)
	if err != nil {
		return err
	}
	if n != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != sha256Hex {
		return ErrDigestMismatch
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if overwrite {
		return targetRoot.Rename(tmpPath, destPath)
	}
	return targetRoot.Link(tmpPath, destPath)
}

func checkExistingRestore(ctx context.Context, root *os.Root, name string, before os.FileInfo, digest string, size int64) error {
	if !before.Mode().IsRegular() || before.Size() != size || IsCloudPlaceholder(before) {
		return os.ErrExist
	}
	file, err := root.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return os.ErrExist
	}
	if err := VerifyReader(ctx, file, digest, size); err != nil {
		if errors.Is(err, ErrDigestMismatch) {
			return os.ErrExist
		}
		return err
	}
	after, err := root.Lstat(name)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return os.ErrExist
	}
	return nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader, buf []byte) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw > 0 {
				total += int64(nw)
			}
			if ew != nil {
				return total, ew
			}
			if nr != nw {
				return total, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				break
			}
			return total, er
		}
	}
	return total, nil
}
