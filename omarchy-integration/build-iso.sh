#!/usr/bin/env bash
set -euo pipefail

project=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
gunner_commit=6d67228f4763faa7cd985f4a091f4268d650f812

if [[ ${1:-} != --prepare && ${1:-} != --build ]] || [[ $# != 2 ]]; then
  echo "Usage: $0 --prepare|--build <pinned Gunner checkout>" >&2
  exit 2
fi
action=$1
gunner=$(realpath "$2")
if [[ $(git -C "$gunner" rev-parse HEAD) != "$gunner_commit" ]]; then
  echo "Expected Gunner commit $gunner_commit" >&2
  exit 1
fi

patch="$project/omarchy-integration/gunner.patch"
apply=true
if ! git -C "$gunner" apply --check "$patch" 2>/dev/null; then
  git -C "$gunner" apply --reverse --check "$patch"
  apply=false
fi
payload="$gunner/configs/airootfs/usr/share/omarchy-setup"
install -d "$payload/mappings"
install -m 0644 "$project"/omarchy-integration/mappings/*.json "$payload/mappings/"
install -m 0755 "$project/omarchy-integration/post-boot" "$payload/post-boot"
(
  cd "$project/scanner"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
    -o "$gunner/configs/airootfs/usr/local/bin/omarchy-auto-setup" ./cmd/omarchy-auto-setup
)
if [[ $apply == true ]]; then
  git -C "$gunner" apply "$patch"
fi
if [[ $action == --build ]]; then
  cd "$gunner"
  git submodule update --init
  OMARCHY_ISO_REF=omarchy-setup-v1 ./bin/omarchy-iso-make --keep-pkg-cache --no-boot-offer
  cd release
  for image in *-omarchy-setup-v1.iso; do
    sha256sum "$image" > "$image.sha256"
  done
fi
