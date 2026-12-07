#!/usr/bin/env bash
set -euo pipefail

live="${1:?pass the prepared Gunner checkout}/configs/airootfs"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work"/{dev/disk/by-label,root,media/omarchy-setup,bin,usr/local/bin}
ln -s "$work/media" "$work/dev/disk/by-label/cidata"
ln -s "$(realpath "$live/usr/local/bin/omarchy-auto-setup")" "$work/usr/local/bin/omarchy-auto-setup"
printf '#!/bin/sh\nexit 0\n' > "$work/bin/udevadm"
cp "$work/bin/udevadm" "$work/bin/umount"
cat > "$work/bin/mount" <<'STUB'
#!/bin/sh
cp -a "$3"/. "$4"/
STUB
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"

printf '{}\n' > "$work/media/user_configuration.json"
printf '{}\n' > "$work/media/user_credentials.json"
printf '{"schema_version":1,"mode":"dark","bar_position":"bottom"}\n' > "$work/media/omarchy-setup/style_profile.json"
printf '{"schema_version":1,"source_os":"windows","hardware":{"gpu_vendor":"unknown","display_scale":1},"canonical_apps":[],"runtimes":{},"git_repos":[],"ai_configs":[]}\n' > "$work/media/omarchy-setup/setup_profile.json"
loader="$live/usr/local/bin/omarchy-cidata-load"
bash "$loader" "$work"
test -f "$work/root/user_credentials.json"
test -f "$work/run/omarchy-setup-cidata/style_profile.json"
test -f "$work/run/omarchy-setup-cidata/setup_profile.json"
test ! -e "$work/run/omarchy-setup-cidata/app_plan.json"

printf '{"schema_version":1,"choices":[{"app":"photoshop","decision":"install","route":"gimp"}]}\n' > "$work/media/omarchy-setup/app_plan.json"
bash "$loader" "$work"
test -f "$work/run/omarchy-setup-cidata/app_plan.json"

printf '{"schema_version":99}\n' > "$work/media/omarchy-setup/app_plan.json"
bash "$loader" "$work"
test -f "$work/run/omarchy-setup-cidata/style_profile.json"
test ! -e "$work/run/omarchy-setup-cidata/app_plan.json"

printf '{"schema_version":99}\n' > "$work/media/omarchy-setup/style_profile.json"
bash "$loader" "$work"
test -f "$work/root/user_credentials.json"
test ! -e "$work/run/omarchy-setup-cidata"
printf 'Valid bundle staged and invalid bundle preserved normal autoinstall\n'

printf '{"omarchy_install":{"migration_manifest_digest":"missing-bundle"}}\n' > "$work/media/user_configuration.json"
if bash "$loader" "$work"; then
  echo 'Loader accepted a single-boot configuration without its migration bundle' >&2
  exit 1
fi
test ! -e "$work/root/user_configuration.json"
printf 'Single-boot configuration rejected before autoinstall without its bundle\n'

project=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
portable="$work/media/migration-bundle"
sum=2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824
digest=5c9a52aaf8843e37ab57bf82d91ee743004953177c109530b9ca8034e1fbf566
mkdir -p "$portable/payload/sha256/2c" "$work/installed"
cp "$project/testdata/manifest/v1/valid/basic.json" "$portable/manifest.json"
printf 'hello' > "$portable/payload/sha256/2c/$sum"
printf '{"omarchy_install":{"migration_manifest_digest":"%s"},"disk_config":{"device_modifications":[{"device":"/dev/disk/by-id/fixture","wipe":true}]}}\n' "$digest" > "$work/media/user_configuration.json"
cat > "$work/bin/findmnt" <<'STUB'
#!/bin/sh
printf '/dev/sdb1\n'
STUB
cat > "$work/bin/lsblk" <<'STUB'
#!/bin/sh
case "$1" in
  -dnrpo) printf '/dev/sda disk\n' ;;
  -snrpo) printf '/dev/sdb1 part\n%s\n' "${FIXTURE_PARENT:-/dev/sdb disk}" ;;
  *) exit 1 ;;
esac
STUB
chmod +x "$work/bin/findmnt" "$work/bin/lsblk"
if FIXTURE_PARENT='/dev/sda disk' bash "$loader" "$work"; then
  echo 'Loader accepted CIDATA backed by the wipe target' >&2
  exit 1
fi
test ! -e "$work/root/user_configuration.json"
bash "$loader" "$work"
test "$( < "$work/run/omarchy-setup-cidata-device")" = "$work/dev/disk/by-label/cidata"
runner="$work/usr/local/bin/omarchy-auto-setup"
"$runner" stage-bundle "$portable" "$work/installed/migration-bundle" "$digest"
test "$( < "$work/installed/migration-bundle/payload/sha256/2c/$sum")" = hello
mkdir "$work/installed/home"
"$runner" restore-bundle --yes --target-home "$work/installed/home" "$work/installed/migration-bundle"
"$runner" restore-bundle --yes --target-home "$work/installed/home" "$work/installed/migration-bundle"
test "$( < "$work/installed/home/Documents/notes.txt")" = hello
printf 'Verified CIDATA bundle staged, restored, and retried on target storage\n'
