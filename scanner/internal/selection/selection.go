// Package selection enumerates and filters user-selected ordinary files safely.
package selection

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/manifest"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/payload"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

// Policy bounds what ordinary files may be selected for backup.
type Policy struct {
	ExcludeDirs  map[string]bool
	MaxFileBytes int64
	MaxTotal     int64
	MaxFiles     int
}

// DefaultPolicy returns the standard v1 manifest-bounded selection policy.
func DefaultPolicy() Policy {
	return Policy{
		ExcludeDirs: map[string]bool{
			".cache":       true,
			"node_modules": true,
			".trash":       true,
			"trash":        true,
			".git":         true,
		},
		MaxFileBytes: manifest.MaxFileBytes,
		MaxTotal:     manifest.MaxPayloadBytes,
		MaxFiles:     manifest.MaxSelectedFiles,
	}
}

// Candidate is a validated, ordinary file eligible for streaming backup.
type Candidate struct {
	ID          string
	RelPath     string
	DisplayPath string
	Size        int64
	ModTime     time.Time
}

// Result holds accepted candidates and policy/error omissions.
type Result struct {
	Candidates []Candidate
	Omissions  []manifest.Omission
	TotalBytes int64
	Incomplete bool
}

// Build validates and filters relPaths under rootDir without following symlinks.
func Build(ctx context.Context, rootDir string, relPaths []string, policy Policy) (Result, error) {
	if strings.TrimSpace(rootDir) == "" {
		return Result{}, errors.New("root directory is required")
	}
	if policy.MaxFileBytes <= 0 {
		policy.MaxFileBytes = manifest.MaxFileBytes
	}
	if policy.MaxTotal <= 0 {
		policy.MaxTotal = manifest.MaxPayloadBytes
	}
	if policy.MaxFiles <= 0 {
		policy.MaxFiles = manifest.MaxSelectedFiles
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return Result{}, err
	}
	defer root.Close()

	res := Result{
		Candidates: []Candidate{},
		Omissions:  []manifest.Omission{},
	}
	seenPaths := map[string]string{}
	omit := func(reason string, incomplete bool) error {
		res.Incomplete = res.Incomplete || incomplete
		if len(res.Omissions) >= manifest.MaxOmissions {
			return errors.New("file selection exceeded the omission limit")
		}
		res.Omissions = append(res.Omissions, manifest.Omission{Category: "files", Reason: reason})
		return nil
	}
	add := func(rel string, info os.FileInfo) error {
		folded := strings.ToLower(rel)
		if previous, ok := seenPaths[folded]; ok {
			if previous == rel {
				return nil
			}
			return omit("excluded-by-policy", true)
		}
		if info.Size() > policy.MaxFileBytes || len(res.Candidates) >= policy.MaxFiles ||
			info.Size() > policy.MaxTotal-res.TotalBytes {
			return omit("too-large", true)
		}
		seenPaths[folded] = rel
		res.Candidates = append(res.Candidates, Candidate{
			ID:      fmt.Sprintf("file:%06d", len(res.Candidates)+1),
			RelPath: rel, DisplayPath: rel, Size: info.Size(), ModTime: info.ModTime().UTC(),
		})
		res.TotalBytes += info.Size()
		return nil
	}

	for _, raw := range relPaths {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		clean := filepath.ToSlash(strings.TrimSpace(raw))
		if clean != "." && !validSelectionPath(clean) {
			if err := omit("excluded-by-policy", true); err != nil {
				return res, err
			}
			continue
		}
		if excludedPath(clean, policy) {
			if err := omit("excluded-by-policy", true); err != nil {
				return res, err
			}
			continue
		}

		info, reason := selectedEntry(root, clean)
		if reason != "" {
			if err := omit(reason, true); err != nil {
				return res, err
			}
			continue
		}
		if !info.IsDir() {
			if err := add(clean, info); err != nil {
				return res, err
			}
			continue
		}
		if err := fs.WalkDir(root.FS(), clean, func(rel string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				return omit("inaccessible", true)
			}
			if rel == clean {
				return nil
			}
			skip := func(reason string, incomplete bool) error {
				if err := omit(reason, incomplete); err != nil {
					return err
				}
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !validSelectionPath(rel) {
				return skip("excluded-by-policy", true)
			}
			if (clean == "." && strings.HasPrefix(rel, ".")) || excludedPath(rel, policy) {
				return skip("excluded-by-policy", false)
			}
			info, err := entry.Info()
			if err != nil {
				return skip("inaccessible", true)
			}
			if payload.IsCloudPlaceholder(info) {
				return skip("cloud-only", true)
			}
			if info.IsDir() {
				return nil
			}
			if !info.Mode().IsRegular() {
				return skip("unsupported", false)
			}
			return add(rel, info)
		}); err != nil {
			return res, err
		}
	}

	return res, nil
}

func validSelectionPath(name string) bool {
	return len(name) <= manifest.MaxPathBytes && profile.SafePath(name) && filepath.IsLocal(filepath.FromSlash(name))
}

func excludedPath(rel string, policy Policy) bool {
	folded := strings.ToLower(rel)
	base := path.Base(folded)
	switch base {
	case ".gitconfig", ".netrc", ".npmrc", ".pypirc":
		return true
	}
	for _, component := range strings.Split(folded, "/") {
		switch component {
		case ".ssh", ".gnupg", ".aws", ".kube":
			return true
		}
	}
	return profile.AIPaths[folded] != "" || base == ".env" || strings.HasPrefix(base, ".env.") ||
		hasExcludedSegment(folded, policy.ExcludeDirs)
}

func hasExcludedSegment(rel string, excluded map[string]bool) bool {
	if len(excluded) == 0 {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if excluded[strings.ToLower(seg)] {
			return true
		}
	}
	return false
}

func selectedEntry(root *os.Root, rel string) (os.FileInfo, string) {
	parts := strings.Split(rel, "/")
	for i := range parts {
		info, err := root.Lstat(filepath.FromSlash(path.Join(parts[:i+1]...)))
		if err != nil {
			return nil, "inaccessible"
		}
		if payload.IsCloudPlaceholder(info) {
			return nil, "cloud-only"
		}
		if i == len(parts)-1 && (info.Mode().IsRegular() || info.IsDir()) {
			return info, ""
		}
		if !info.IsDir() {
			break
		}
	}
	return nil, "unsupported"
}
