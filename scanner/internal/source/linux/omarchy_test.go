package linux

import (
	"context"
	"errors"
	"testing"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
)

type mockLinuxRunner struct {
	outputs map[string]string
}

func (m mockLinuxRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := name
	if len(args) > 0 {
		key = name + " " + args[0]
	}
	if out, ok := m.outputs[key]; ok {
		return []byte(out), nil
	}
	return nil, errors.New("not mocked")
}

func (m mockLinuxRunner) Run(ctx context.Context, name string, args ...string) error { return nil }
func (m mockLinuxRunner) RunProcess(ctx context.Context, p execx.Process) error      { return nil }

func TestCollectOmarchySnapshot(t *testing.T) {
	runner := mockLinuxRunner{
		outputs: map[string]string{
			"pacman -Qqen": "base\nneovim\ngit\n",
			"pacman -Qqem": "yay-bin\n",
			"flatpak list": "com.obsproject.Studio\tflathub\n",
			"mise ls":      `{"go":[{"version":"1.25.0","installed":true}]}`,
			"lsblk -J":     `{"blockdevices":[{"name":"nvme0n1","path":"/dev/nvme0n1","size":1000204886016,"type":"disk","hotplug":false,"children":[{"name":"nvme0n1p3","path":"/dev/nvme0n1p3","fstype":"ntfs","type":"part","pkname":"nvme0n1"}]}]}`,
		},
	}
	snap, err := CollectOmarchySnapshot(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.OfficialPackages) != 3 || snap.AURPackages[0] != "yay-bin" || snap.Flatpaks[0] != (Flatpak{ID: "com.obsproject.Studio", Origin: "flathub"}) {
		t.Fatalf("unexpected package snapshot: %+v", snap)
	}
	if snap.MiseRuntimes["go"] != "1.25.0" {
		t.Fatalf("expected mise go 1.25.0, got %+v", snap.MiseRuntimes)
	}
	if len(snap.Disks) != 1 || snap.Disks[0].Name != "nvme0n1" {
		t.Fatalf("expected nvme0n1 disk, got %+v", snap.Disks)
	}
}
