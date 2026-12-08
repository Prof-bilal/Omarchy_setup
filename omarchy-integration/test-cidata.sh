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
source_home="$work/source-home"
scanner="$work/omarchy-scan"
mkdir -p "$source_home/Documents" "$work/installed" "$work/export"
printf 'hello' > "$source_home/Documents/notes.txt"
(
  cd "$project/scanner"
  go build -o "$scanner" ./cmd/omarchy-scan
)
HOME="$source_home" PATH="$work/bin" "$scanner" --non-interactive --yes --bundle --files Documents/notes.txt --out "$work/export"
cp -a "$work/export/migration-bundle" "$portable"
"$scanner" --inspect-bundle "$portable"
digest=$(jq -r '.integrity.manifest_digest' "$portable/manifest.json")
test -n "$digest" && test "$digest" != null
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
"$scanner" --inspect-bundle "$work/installed/migration-bundle"
mkdir "$work/installed/home"
"$runner" restore-bundle --target omarchy --target-home "$work/installed/home" --skip-packages --dry-run "$work/installed/migration-bundle"
"$runner" restore-bundle --target omarchy --target-home "$work/installed/home" --skip-packages --yes "$work/installed/migration-bundle"
"$runner" restore-bundle --target omarchy --target-home "$work/installed/home" --skip-packages --yes "$work/installed/migration-bundle"
test "$( < "$work/installed/home/Documents/notes.txt")" = hello
printf 'Verified CIDATA bundle staged, restored, and retried on target storage\n'
