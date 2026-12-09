#!/usr/bin/env bash
set -euo pipefail

if [[ ($# != 3 && $# != 4 && $# != 5) || ($1 != ubuntu && $1 != fedora) ]]; then
  echo "Usage: $0 ubuntu|fedora <verified-amd64-cloud-qcow2> <x86-64-UEFI-firmware> [x86-64-UEFI-vars [source-bundle]]" >&2
  exit 2
fi
distro=$1
image=$(realpath -e -- "$2")
firmware=$(realpath -e -- "$3")
vars=${4:-}
source_bundle=${5:-}
if [[ -n "$vars" ]]; then
  vars=$(realpath -e -- "$vars")
fi
if [[ -n "$source_bundle" ]]; then
  source_bundle=$(realpath -e -- "$source_bundle")
  test -d "$source_bundle"
fi
test -f "$image"
test -f "$firmware"
if [[ -n "$vars" ]]; then test -f "$vars"; fi
project=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d /tmp/omarchy-restore-vm.XXXXXX)
printf 'VM test artifacts: %s\n' "$work"
if [[ -n "$vars" ]]; then
  cp -- "$vars" "$work/OVMF_VARS.fd"
  vars=$work/OVMF_VARS.fd
fi

(
  cd "$project/scanner"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -c -o "$work/restore.test" ./cmd/omarchy-auto-setup
)
seed_files=(
  "meta-data=$project/omarchy-integration/vm-smoke/meta-data"
  "user-data=$project/omarchy-integration/vm-smoke/user-data"
  "restore.test=$work/restore.test"
)
if [[ -n "$source_bundle" ]]; then
  seed_files+=("source-bundle=$source_bundle")
fi
xorriso -as mkisofs -quiet -volid CIDATA -joliet -rock -output "$work/seed.iso" -graft-points "${seed_files[@]}"
qemu-img create -q -f qcow2 -F qcow2 -b "$image" "$work/guest.qcow2" 8G
truncate -s 32M "$work/results.raw"
mkfs.ext4 -q -L omarchy-results "$work/results.raw"

accel=tcg
if [[ -r /dev/kvm && -w /dev/kvm ]]; then
  accel=kvm
fi
qemu_args=(
  -nodefaults -machine "q35,accel=$accel" -smp 2 -m 1536
  -display none -monitor none -serial "file:$work/serial.log" -no-reboot
  -drive "file=$work/guest.qcow2,if=virtio,format=qcow2"
  -drive "file=$work/seed.iso,media=cdrom,readonly=on"
  -drive "file=$work/results.raw,if=virtio,format=raw"
  -nic user,model=virtio-net-pci
)
if [[ -n "$vars" ]]; then
  qemu_args+=( -drive "if=pflash,format=raw,readonly=on,file=$firmware" -drive "if=pflash,format=raw,file=$vars" )
else
  qemu_args+=( -bios "$firmware" )
fi
if [[ "$distro" == ubuntu ]]; then
  qemu_args+=( -smbios type=1,serial=ds=nocloud )
fi
if ! timeout 15m qemu-system-x86_64 "${qemu_args[@]}"; then
  tail -n 100 "$work/serial.log" >&2
  exit 1
fi
result=$(debugfs -R 'cat /result' "$work/results.raw" 2>/dev/null || true)
printf '%s\n' "$result"
if ! grep -q '^result=pass$' <<<"$result"; then
  debugfs -R 'cat /guest.log' "$work/results.raw" 2>/dev/null || true
  sed -n '/=== RUN   TestNativePackageRestore/,$p' "$work/serial.log" >&2 || true
  grep -En 'TestNativePackageRestore|Error:|ERROR|FAIL|Unexpected test guest' "$work/serial.log" >&2 || true
  tail -n 40 "$work/serial.log" >&2
  exit 1
fi
if ! grep -q '^native_test=pass$' <<<"$result"; then
	grep -En 'TestNativePackageRestore|Error:|ERROR|FAIL|Unexpected test guest' "$work/serial.log" >&2 || true
	tail -n 40 "$work/serial.log" >&2
	exit 1
fi
if [[ -n "$source_bundle" ]] && ! grep -q '^source_test=pass$' <<<"$result"; then
  grep -En 'TestNativeSourceBundle|Error:|ERROR|FAIL|Unexpected test guest' "$work/serial.log" >&2 || true
  tail -n 40 "$work/serial.log" >&2
  exit 1
fi
grep -E 'TestNativePackageRestore|Restore complete|OMARCHY_VM_SMOKE_PASS' "$work/serial.log" || printf 'VM test passed; result volume records native_test=pass\n'
