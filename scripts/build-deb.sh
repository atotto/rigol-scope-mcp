#!/usr/bin/env bash

set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <vMAJOR.MINOR.PATCH>" >&2
  exit 2
fi

tag=$1
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "tag must have the form vMAJOR.MINOR.PATCH: $tag" >&2
  exit 2
fi
version=${tag#v}

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
project_dir=$(cd -- "$script_dir/.." && pwd)
release_dir="$project_dir/.release"
deb_dir="$release_dir/deb"
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/rigol-scope-mcp-deb.XXXXXX")
trap 'rm -rf -- "$work_dir"' EXIT

mkdir -p "$deb_dir"
find "$deb_dir" -maxdepth 1 -type f -name '*.deb' -delete

cd "$project_dir"

for arch in amd64 arm64; do
  binary_dir="$release_dir/linux/$arch"
  mkdir -p "$binary_dir"

  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
    go build -trimpath -ldflags='-s -w' -o "$binary_dir/rigol-scope-mcp" .

  go-bin-deb generate \
    --file deb.json \
    --version "$version" \
    --arch "$arch" \
    --compression xz \
    --wd "$work_dir/$arch" \
    --output "$deb_dir"
done
