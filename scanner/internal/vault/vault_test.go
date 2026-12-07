package vault

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
)

func TestVaultRoundTripAndRestore(t *testing.T) {
	var encoded bytes.Buffer
	entries := []Entry{{"ssh/id_test", []byte("fixture key")}, {"gitconfig", []byte("[user]\nname = \"Fixture\"\n")}}
	if err := Pack(&encoded, "fixture passphrase", entries); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded.Bytes(), entries[0].Data) {
		t.Fatal("unencrypted content")
	}
	decoded, err := Unpack(bytes.NewReader(encoded.Bytes()), "fixture passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unpack(bytes.NewReader(encoded.Bytes()), "incorrect"); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, entry := range decoded {
		if err := Restore(root, entry); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, ".ssh", "id_test")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("key mode: %o", info.Mode().Perm())
	}
	if err := Restore(root, decoded[0]); err != nil {
		t.Fatal(err)
	}
	if err := Restore(root, Entry{decoded[0].Name, []byte("conflicting key")}); err == nil {
		t.Fatal("conflicting key replaced")
	}
}
func TestRejectArchiveEntry(t *testing.T) {
	for _, test := range []struct {
		name string
		kind byte
		body string
	}{
		{"ssh/../outside", tar.TypeReg, "x"},
		{"ssh/escape", tar.TypeSymlink, ""},
		{"gitconfig", tar.TypeReg, "[include]\npath = \"fixture\"\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var encoded bytes.Buffer
			recipient, err := age.NewScryptRecipient("fixture")
			if err != nil {
				t.Fatal(err)
			}
			recipient.SetWorkFactor(10)
			encrypted, err := age.Encrypt(&encoded, recipient)
			if err != nil {
				t.Fatal(err)
			}
			zip := gzip.NewWriter(encrypted)
			archive := tar.NewWriter(zip)
			if err := archive.WriteHeader(&tar.Header{Name: test.name, Typeflag: test.kind, Size: int64(len(test.body))}); err != nil {
				t.Fatal(err)
			}
			if _, err := archive.Write([]byte(test.body)); err != nil {
				t.Fatal(err)
			}
			for _, close := range []func() error{archive.Close, zip.Close, encrypted.Close} {
				if err := close(); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Unpack(&encoded, "fixture"); err == nil {
				t.Fatal("unsafe entry accepted")
			}
		})
	}
}

func TestSystemEntriesStayManualRecoveryOnly(t *testing.T) {
	entries := SystemEntries(map[string][]byte{
		"system/etc/hostname":    []byte("fixture\n"),
		"system/etc/locale.conf": []byte("LANG=en_US.UTF-8\n"),
		"system/etc/passwd":      []byte("must not be included"),
	})
	if len(entries) != 2 || entries[0].Name != "system/etc/hostname" || entries[1].Name != "system/etc/locale.conf" {
		t.Fatalf("unexpected system entries: %+v", entries)
	}
	var encoded bytes.Buffer
	if err := Pack(&encoded, "fixture passphrase", entries); err != nil {
		t.Fatal(err)
	}
	decoded, err := Unpack(bytes.NewReader(encoded.Bytes()), "fixture passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if decoded[0].Name != ".omarchy-setup/system/etc/hostname" || decoded[1].Name != ".omarchy-setup/system/etc/locale.conf" {
		t.Fatalf("system entries were not marked manual-only: %+v", decoded)
	}
}
