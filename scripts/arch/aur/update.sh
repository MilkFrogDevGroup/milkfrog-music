#!/usr/bin/env bash
# Refresh the AUR package from a published GitHub release.
#
#   scripts/arch/aur/update.sh 0.3.3        # rewrite PKGBUILD + .SRCINFO
#   scripts/arch/aur/update.sh 0.3.3 --push # ...and push to the AUR remote
#
# The release already carries the pacman package, so this only has to point
# the PKGBUILD at the new one and take its checksums. `.SRCINFO` is generated
# by `makepkg --printsrcinfo` inside an archlinux container, because AUR
# rejects a hand-written one and the file must match the PKGBUILD exactly.
#
# `--push` needs an SSH key AUR accepts at ssh://aur@aur.archlinux.org. In CI
# that key comes from the AUR_SSH_PRIVATE_KEY secret; locally, from
# $AUR_SSH_PRIVATE_KEY or whatever ssh-agent already holds.
set -euo pipefail

usage() {
  echo "usage: $0 <version> [--push]" >&2
  exit 64
}

version=${1:-}
[ -n "$version" ] || usage
push=false
for arg in "${@:2}"; do
  case "$arg" in
    --push) push=true ;;
    *) usage ;;
  esac
done

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)
pkgdir="$root/scripts/arch/aur/milkfrog-music-bin"
pkgname=milkfrog-music-bin

version=${version#v}
[[ "$version" =~ ^[0-9]+(\.[0-9]+)+(rc[0-9]+)?$ ]] || {
  echo "not a release version: $version" >&2
  exit 64
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

curl_() {
  curl -fsSL --retry 3 --retry-delay 2 -o "$2" "$1"
}

work=$(mktemp -d "${TMPDIR:-/tmp}/milkfrog-aur.XXXXXX")
trap 'rm -rf "$work"' EXIT

base="https://github.com/MilkFrogDevGroup/milkfrog-music/releases/download/v${version}"
# Release files carry the pkgrel `scripts/arch/build.sh` gave them, always 1.
# It is not this package's pkgrel, which is 2 or more for a packaging-only
# rebuild and never renames an upstream file.
artifact_rel=1
for arch in x86_64 aarch64; do
  file="milkfrog-music-${version}-${artifact_rel}-${arch}.pkg.tar.zst"
  echo "fetching $file" >&2
  curl_ "$base/$file" "$work/$file"
  # A 404 or an HTML error page would otherwise hash into a believable value.
  bsdtar -tf "$work/$file" >/dev/null 2>&1 || {
    echo "$file is not a pacman package" >&2
    exit 1
  }
done

x86_64_sum=$(sha256 "$work/milkfrog-music-${version}-${artifact_rel}-x86_64.pkg.tar.zst")
aarch64_sum=$(sha256 "$work/milkfrog-music-${version}-${artifact_rel}-aarch64.pkg.tar.zst")
echo "x86_64  $x86_64_sum" >&2
echo "aarch64 $aarch64_sum" >&2

sed -e "s/^pkgver=.*/pkgver=${version}/" \
  -e "s/^sha256sums_x86_64=.*/sha256sums_x86_64=('${x86_64_sum}')/" \
  -e "s/^sha256sums_aarch64=.*/sha256sums_aarch64=('${aarch64_sum}')/" \
  "$pkgdir/PKGBUILD" >"$work/PKGBUILD"

# scripts/arch/aur/milkfrog-music-bin is a mirror of the AUR repo, so the
# checked-in PKGBUILD is what `update.sh` last wrote.
mv "$work/PKGBUILD" "$pkgdir/PKGBUILD"

echo "generating .SRCINFO" >&2
if command -v docker >/dev/null 2>&1; then
  docker run --rm -v "$pkgdir:/src:ro" archlinux:base-devel bash -c '
    set -e
    useradd -m builder
    mkdir -p /home/builder/build && cp /src/PKGBUILD /home/builder/build/
    chown -R builder:builder /home/builder/build
    runuser -u builder -- bash -c "cd ~/build && makepkg --printsrcinfo"
  ' >"$work/.SRCINFO"
  mv "$work/.SRCINFO" "$pkgdir/.SRCINFO"
else
  echo "docker is required to generate .SRCINFO; PKGBUILD was updated but .SRCINFO was not" >&2
  exit 1
fi

grep -q "^	pkgver = ${version}$" "$pkgdir/.SRCINFO" || {
  echo ".SRCINFO does not carry ${version}" >&2
  exit 1
}

# This package's own pkgrel, which the AUR commit message carries; it is not
# the number in the release file name.
pkgrel=$(sed -n 's/^pkgrel=//p' "$pkgdir/PKGBUILD" | head -n 1)
[ -n "$pkgrel" ] || {
  echo "no pkgrel in $pkgdir/PKGBUILD" >&2
  exit 1
}

[ "$push" = true ] || {
  echo "updated $pkgdir; rerun with --push to publish" >&2
  exit 0
}

# AUR_REMOTE is for testing the push without the real AUR, e.g. a local bare
# repository; it is unset for real runs.
aur="${AUR_REMOTE:-ssh://aur@aur.archlinux.org/${pkgname}.git}"
if [ -n "${AUR_SSH_PRIVATE_KEY:-}" ]; then
  key="$work/aur"
  printf '%s\n' "$AUR_SSH_PRIVATE_KEY" >"$key"
  chmod 600 "$key"
  # ssh answers "error in libcrypto" for a key that is not one, which says
  # neither what is wrong nor which secret to look at; name it here instead,
  # before the clone spends three retries on it.
  ssh-keygen -y -f "$key" >/dev/null 2>&1 || {
    echo "AUR_SSH_PRIVATE_KEY is not a private key ssh-keygen can read" >&2
    exit 1
  }
  export GIT_SSH_COMMAND="ssh -i $key -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"
fi

repo="$work/aur-repo"
# AUR drops the connection now and then; three tries, five seconds apart, is
# cheaper than a red workflow run.
cloned=false
for attempt in 1 2 3; do
  rm -rf "$repo" # a failed clone leaves a half-written directory behind
  if git clone -q --depth 1 "$aur" "$repo" 2>/dev/null; then
    cloned=true
    break
  fi
  sleep 5
done
[ "$cloned" = true ] || {
  # A package that does not exist yet cannot be cloned; its first push has to
  # create it.
  mkdir -p "$repo" && git -C "$repo" init -q
  git -C "$repo" remote add origin "$aur" 2>/dev/null || true
}

cp "$pkgdir/PKGBUILD" "$pkgdir/.SRCINFO" "$repo/"

git -C "$repo" add PKGBUILD .SRCINFO
if git -C "$repo" diff --cached --quiet; then
  echo "AUR already has ${version}" >&2
  exit 0
fi
git -C "$repo" -c user.name="${AUR_GIT_NAME:-Beriholic}" \
  -c user.email="${AUR_GIT_EMAIL:-hi@beriholic.cv}" \
  commit -q -m "upgpkg: ${pkgname} ${version}-${pkgrel}"
pushed=false
for attempt in 1 2 3; do
  if git -C "$repo" push -q origin HEAD:master 2>"$work/push.err"; then
    pushed=true
    break
  fi
  # A missing email verification or a rejected key is not worth retrying;
  # neither is a key file ssh cannot load, which fails identically every time.
  if grep -qiE 'not verified|Permission denied|does not appear to be a git repository|Load key|libcrypto' "$work/push.err"; then
    break
  fi
  sleep 5
done
[ "$pushed" = true ] || {
  cat "$work/push.err" >&2
  echo "failed to push ${pkgname} ${version}-${pkgrel} to AUR" >&2
  exit 1
}
echo "pushed ${pkgname} ${version}-${pkgrel} to AUR" >&2
