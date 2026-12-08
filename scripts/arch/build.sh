#!/usr/bin/env bash
# Build an Arch Linux package from a `mygo build` Linux stage.
#
#   scripts/arch/build.sh build/linux-amd64 x86_64
#   scripts/arch/build.sh build/linux-arm64 aarch64
#
# The stage is the directory `mygo build` writes for linux/amd64 or
# linux/arm64. VERSION may override the version in mygo.json. The third
# argument is the output directory, build/arch by default.
#
# makepkg refuses to run as root. In the release container this script
# creates a builder user and re-runs itself as that user; run it as a
# normal user elsewhere.
set -euo pipefail

usage() {
  echo "usage: $0 <stage-dir> <x86_64|aarch64> [out-dir]" >&2
  exit 64
}

stage=${1:-}
arch=${2:-}
out=${3:-}
[ -n "$stage" ] && [ -n "$arch" ] || usage

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
case "$arch" in
  amd64 | x86_64) arch=x86_64 ;;
  arm64 | aarch64) arch=aarch64 ;;
  *)
    echo "unsupported architecture: $arch" >&2
    exit 64
    ;;
esac

stage=$(cd "$stage" && pwd)
out=${out:-"$root/build/arch"}
mkdir -p "$out"
out=$(cd "$out" && pwd)

if command -v jq >/dev/null 2>&1; then
  slug=$(jq -r .slug "$root/mygo.json")
else
  slug=$(sed -n 's/^[[:space:]]*"slug"[[:space:]]*:[[:space:]]*"\([^" ]*\)".*/\1/p' "$root/mygo.json" | head -n 1)
fi
[[ "$slug" =~ ^[a-z0-9][a-z0-9-]*$ ]] || { echo "invalid package slug: $slug" >&2; exit 1; }

version=${VERSION:-}
if [ -z "$version" ]; then
  if command -v jq >/dev/null 2>&1; then
    version=$(jq -r .version "$root/mygo.json")
  else
    version=$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$root/mygo.json" | head -n 1)
  fi
fi
version=${version#v}
[ -n "$version" ] || {
  echo "no version in mygo.json" >&2
  exit 1
}
# Arch pkgver may not contain hyphens.
pkgver=${version//-/_}

for file in "$slug" "$slug.desktop" "$slug.png"; do
  [ -f "$stage/$file" ] || {
    echo "missing $stage/$file" >&2
    exit 1
  }
done
[ -f "$root/LICENSE" ] || {
  echo "missing $root/LICENSE" >&2
  exit 1
}

if [ "$(id -u)" -eq 0 ]; then
  useradd -m builder 2>/dev/null || true
  chown -R builder:builder "$out"
  exec runuser -u builder -- env HOME=/home/builder VERSION="$version" \
    "$0" "$stage" "$arch" "$out"
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/milkfrog-arch.XXXXXX")
trap 'rm -rf "$work"' EXIT

cp "$stage/$slug" "$stage/$slug.desktop" \
  "$stage/$slug.png" "$root/LICENSE" "$work/"
cp "$root/resources/"{Desktop-Audio-Notices.md,go-aac-*.txt,go-m4a-MIT.txt,go-mp3-MIT.txt,simd-MIT.txt} "$work/"
sed -e "s|@slug@|$slug|g" -e "s|@pkgver@|$pkgver|g" -e "s|@arch@|$arch|g" \
  "$root/scripts/arch/PKGBUILD" >"$work/PKGBUILD"

makepkg_args=(--nodeps --noconfirm --force --clean)
if [ "$arch" = aarch64 ]; then
  # The package only carries prebuilt files, so an x86_64 machine can make
  # the aarch64 package too; CARCH names the package and CHOST matches it.
  cp /etc/makepkg.conf "$work/makepkg.conf"
  sed -i 's/^CARCH=.*/CARCH="aarch64"/; s/^CHOST=.*/CHOST="aarch64-unknown-linux-gnu"/' \
    "$work/makepkg.conf"
  makepkg_args+=(--config "$work/makepkg.conf")
fi

(cd "$work" && makepkg "${makepkg_args[@]}")

packages=("$work"/*.pkg.tar.zst)
[ "${#packages[@]}" -eq 1 ] || {
  echo "makepkg wrote ${#packages[@]} packages, want one" >&2
  exit 1
}
mv "${packages[0]}" "$out/"
echo "built $out/$(basename "${packages[0]}")"
