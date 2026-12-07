package vault

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"filippo.io/age"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
)

const maxFile = 2 << 20

type Entry struct {
	Name string
	Data []byte
}

func destination(name string) string {
	if !profile.SafePath(name) {
		return ""
	}
	if rel, ok := strings.CutPrefix(name, "system/etc/"); ok && slices.Contains([]string{"hostname", "locale.conf", "vconsole.conf"}, rel) {
		return ".omarchy-setup/system/etc/" + rel
	}
	if name == "gitconfig" {
		return ".gitconfig"
	}
	if rel, ok := strings.CutPrefix(name, "ai_configs/"); ok && profile.AIPaths[rel] != "" {
		return rel
	}
	if base, ok := strings.CutPrefix(name, "ssh/"); ok && !strings.Contains(base, "/") && !strings.HasPrefix(base, ".") {
		switch base {
		case "config", "authorized_keys", "known_hosts", "known_hosts.old", "rc", "environment":
			return ""
		}
		return ".ssh/" + base
	}
	return ""
}

// SystemEntries returns the small allowlisted /etc payload for manual recovery.
func SystemEntries(files map[string][]byte) []Entry {
	keys := make([]string, 0, len(files))
	for name := range files {
		if destination(name) != "" {
			keys = append(keys, name)
		}
	}
	slices.Sort(keys)
	entries := make([]Entry, 0, len(keys))
	for _, name := range keys {
		entries = append(entries, Entry{Name: name, Data: append([]byte(nil), files[name]...)})
	}
	return entries
}

func Collect(homes []string) []Entry {
	entries, _ := CollectContext(context.Background(), homes, execx.OSRunner{})
	return entries
}

func CollectContext(ctx context.Context, homes []string, commands execx.Runner) ([]Entry, error) {
	if commands == nil {
		commands = execx.OSRunner{}
	}
	entries := map[string][]byte{}
	for _, home := range homes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		root, err := os.OpenRoot(home)
		if err != nil {
			continue
		}
		for rel := range profile.AIPaths {
			name := "ai_configs/" + rel
			if _, exists := entries[name]; exists {
				continue
			}
			if data, err := profile.Read(root, rel, maxFile); err == nil {
				entries[name] = data
			}
		}
		if dir, err := root.Lstat(".ssh"); err == nil && dir.IsDir() {
			children, _ := os.ReadDir(filepath.Join(home, ".ssh"))
			for _, child := range children {
				name := "ssh/" + child.Name()
				if destination(name) == "" {
					continue
				}
				if _, exists := entries[name]; exists {
					continue
				}
				if data, err := profile.Read(root, ".ssh/"+child.Name(), maxFile); err == nil {
					if bytes.HasPrefix(data, []byte("-----BEGIN ")) && bytes.Contains(data, []byte("PRIVATE KEY-----")) ||
						strings.HasSuffix(child.Name(), ".pub") && (bytes.HasPrefix(data, []byte("ssh-")) || bytes.HasPrefix(data, []byte("ecdsa-")) || bytes.HasPrefix(data, []byte("sk-"))) {
						entries[name] = data
					}
				}
			}
		}
		root.Close()
	}
	if len(homes) > 0 {
		var config strings.Builder
		for _, item := range []struct{ section, key string }{{"user", "name"}, {"user", "email"}, {"init", "defaultBranch"}} {
			args := []string{"config", "--file", filepath.Join(homes[len(homes)-1], ".gitconfig"), "--no-includes", "--get", item.section + "." + item.key}
			if data, err := commands.Output(ctx, "git", args...); err == nil {
				value := strings.TrimSpace(string(data))
				if value != "" && !strings.ContainsAny(value, "\r\n\x00") {
					fmt.Fprintf(&config, "[%s]\n\t%s = %q\n", item.section, item.key, value)
				}
			}
		}
		if config.Len() > 0 {
			entries["gitconfig"] = []byte(config.String())
		}
	}
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	result := make([]Entry, 0, len(entries))
	for _, key := range keys {
		result = append(result, Entry{key, entries[key]})
	}
	return result, ctx.Err()
}

func Pack(w io.Writer, pass string, entries []Entry) error {
	var size int
	seen := map[string]bool{}
	for _, entry := range entries {
		size += len(entry.Data) + 1024
		if destination(entry.Name) == "" || seen[entry.Name] || len(entry.Data) > maxFile || size > profile.MaxVault/2 {
			return errors.New("invalid or oversized vault contents")
		}
		seen[entry.Name] = true
	}
	recipient, err := age.NewScryptRecipient(pass)
	if err != nil {
		return err
	}
	cipher, err := age.Encrypt(w, recipient)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(cipher)
	archive := tar.NewWriter(gz)
	for _, entry := range entries {
		if err := archive.WriteHeader(&tar.Header{Name: entry.Name, Mode: 0600, Size: int64(len(entry.Data)), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := archive.Write(entry.Data); err != nil {
			return err
		}
	}
	return errors.Join(archive.Close(), gz.Close(), cipher.Close())
}

func Unpack(r io.Reader, pass string) ([]Entry, error) {
	identity, err := age.NewScryptIdentity(pass)
	if err != nil {
		return nil, err
	}
	identity.SetMaxWorkFactor(20)
	plain, err := age.Decrypt(r, identity)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(plain)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	limited := &io.LimitedReader{R: gz, N: profile.MaxVault}
	archive := tar.NewReader(limited)
	entries := []Entry{}
	seen := map[string]bool{}
	for {
		h, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		rel := destination(h.Name)
		if rel == "" || seen[rel] || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > maxFile {
			return nil, errors.New("vault contains an unsupported entry")
		}
		data, err := io.ReadAll(archive)
		if err != nil || int64(len(data)) != h.Size {
			return nil, errors.New("incomplete vault entry")
		}
		// Imported Git settings can execute commands, so accept only the exported keys.
		if rel == ".gitconfig" && !portableGit(data) {
			return nil, errors.New("vault contains unsupported Git settings")
		}
		entries = append(entries, Entry{rel, data})
		seen[rel] = true
	}
	if _, err := io.Copy(io.Discard, limited); err != nil {
		return nil, err
	}
	if limited.N == 0 {
		return nil, errors.New("vault exceeds import limit")
	}
	return entries, nil
}
func portableGit(data []byte) bool {
	section := ""
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		if line == "[user]" || line == "[init]" {
			section = line
			continue
		}
		key, value, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok || !((section == "[user]" && (key == "name" || key == "email")) || (section == "[init]" && key == "defaultBranch")) {
			return false
		}
		if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
			return false
		}
		escaped := false
		for _, c := range value[1 : len(value)-1] {
			if escaped {
				if c != '\\' && c != '"' {
					return false
				}
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' || c < 32 {
				return false
			}
		}
		if escaped {
			return false
		}
	}
	return true
}

func Restore(root *os.Root, entry Entry) error {
	if parent := path.Dir(entry.Name); parent != "." {
		if err := root.MkdirAll(parent, 0700); err != nil {
			return err
		}
		info, err := root.Lstat(parent)
		if err != nil || !info.IsDir() || parent == ".ssh" && info.Mode().Perm()&0077 != 0 {
			return errors.New("invalid credential directory")
		}
	}
	current, err := profile.Read(root, entry.Name, maxFile)
	if err == nil && bytes.Equal(current, entry.Data) {
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("existing or inaccessible file: %s", entry.Name)
	}
	f, err := root.OpenFile(entry.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(entry.Data)
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = root.Remove(entry.Name)
	}
	return err
}
