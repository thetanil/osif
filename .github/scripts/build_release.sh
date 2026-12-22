#!/usr/bin/env bash
# Build the command-line tools for every release platform.
#
# Writes one archive per platform to DIR, named osif_VERSION_OS_ARCH, holding
# osif-validate, osif-render, osif-pack, LICENSE and the licenses of the
# modules built into them, and SHA256SUMS. Then unpacks the archive for the
# machine it runs on and checks that its osif-validate prints the latest
# schema unchanged and accepts the examples.
#
# Usage: build_release.sh VERSION DIR    (from the repository root)
set -euo pipefail

[ $# -eq 2 ] || { echo "usage: build_release.sh VERSION DIR" >&2; exit 2; }
version=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
[ -z "$(ls -A "$out")" ] || { echo "$out is not empty" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The licenses ask for their text to go with a binary copy.
notices=$work/THIRD_PARTY_LICENSES
{
  echo "These tools include the Go standard library and the modules below."
  printf '\n==== Go\n\n'
  cat "$(go env GOROOT)/LICENSE"
} > "$notices"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/... |
  sort -u | while read -r path ver dir; do
    printf '\n==== %s %s\n\n' "$path" "$ver"
    find "$dir" -maxdepth 1 -iname '*LICENSE*' -print -quit | grep . > "$work/found" ||
      { echo "$path has no license file" >&2; exit 1; }
    cat "$(cat "$work/found")"
  done >> "$notices"

for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  os=${platform%/*} arch=${platform#*/}
  name=osif_${version}_${os}_${arch}
  mkdir "$work/$name"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "$work/$name/" \
    ./cmd/osif-validate ./cmd/osif-render ./cmd/osif-pack
  cp LICENSE "$notices" "$work/$name/"
  if [ "$os" = windows ]; then
    (cd "$work" && zip -q -r "$out/$name.zip" "$name")
  else
    tar -C "$work" --owner=0 --group=0 -czf "$out/$name.tar.gz" "$name"
  fi
done
(cd "$out" && sha256sum osif_* > SHA256SUMS && cat SHA256SUMS)

host=osif_${version}_$(go env GOHOSTOS)_$(go env GOHOSTARCH)
mkdir "$work/check"
tar -C "$work/check" -xzf "$out/$host.tar.gz"
validate=$work/check/$host/osif-validate
latest=$(ls schema/osif-*.schema.json | sort -V | tail -n 1)
"$validate" -schema | cmp - "$latest"
"$validate" examples/*/*.osif.flac
