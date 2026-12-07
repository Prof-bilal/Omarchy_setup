#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 3 || ($1 != ubuntu && $1 != fedora) ]]; then
  echo "Usage: $0 ubuntu|fedora <verified-amd64-cloud-qcow2> <x86-64-UEFI-firmware>" >&2
  exit 2
fi
distro=$1
image=$(realpath -e -- "$2")
firmware=$(realpath -e -- "$3")
test -f "$image"
test -f "$firmware"
project=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d /tmp/omarchy-restore-vm.XXXXXX)
printf 'VM test artifacts: %s\n' "$work"

(
  cd "$project/scanner"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -c -o "$work/restore.test" ./cmd/omarchy-auto-setup
)
seed_files=(
  "meta-data=$project/omarchy-integration/vm-smoke/meta-data"
  "user-data=$project/omarchy-integration/vm-smoke/user-data"
  "restore.test=$work/restore.test"
)
xorriso -as mkisofs -quiet -volid cidata -joliet -rock -output "$work/seed.iso" -graft-points "${seed_files[@]}"
qemu-img create -q -f qcow2 -F qcow2 -b "$image" "$work/guest.qcow2" 8G

accel=tcg
if [[ -r /dev/kvm && -w /dev/kvm ]]; then
  accel=kvm
fi
qemu_args=(
  -nodefaults -machine "q35,accel=$accel" -smp 2 -m 1536
  -display none -monitor none -serial "file:$work/serial.log" -no-reboot
  -bios "$firmware"
  -drive "file=$work/guest.qcow2,if=virtio,format=qcow2"
  -drive "file=$work/seed.iso,if=virtio,format=raw,readonly=on"
  -nic user,model=virtio-net-pci
)
if ! timeout 15m qemu-system-x86_64 "${qemu_args[@]}"; then
  tail -n 100 "$work/serial.log" >&2
  exit 1
fi
if ! rg -q "OMARCHY_VM_SMOKE_PASS:$distro" "$work/serial.log"; then
  rg -n 'TestNativePackageRestore|Error:|ERROR|FAIL|Unexpected test guest' "$work/serial.log" >&2 || true
  tail -n 40 "$work/serial.log" >&2
  exit 1
fi
rg 'TestNativePackageRestore|Restore complete|OMARCHY_VM_SMOKE_PASS' "$work/serial.log"
