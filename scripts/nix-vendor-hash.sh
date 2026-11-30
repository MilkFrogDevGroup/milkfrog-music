#!/usr/bin/env bash
# Rewrites the vendorHash in nix/package.nix to the one the current go.mod and
# go.sum need, then builds the package to prove the file and the dependencies
# agree. The hash comes from what Nix itself reports, so this needs nothing
# beyond Nix and does not depend on nixpkgs tooling such as nix-update.
set -euo pipefail

cd "$(dirname "$0")/.."

file="nix/package.nix"
log="$(mktemp)"
trap 'rm -f "$log"' EXIT

current="$(sed -n 's/^[[:space:]]*vendorHash = "\(sha256-[^"]*\)";.*/\1/p' "$file" | head -1)"
if [ -z "$current" ]; then
  echo "no vendorHash line in $file" >&2
  exit 1
fi

# Building only the module set is cheap once it is in the store, and it is
# the derivation that actually carries the hash. When it builds, the file is
# already right and nothing is rewritten.
if nix build .#default.goModules --no-link >"$log" 2>&1; then
  echo "vendorHash is current: $current"
  exit 0
fi

got="$(grep -oE 'got: +sha256-[A-Za-z0-9+/=]+' "$log" | head -1 | awk '{print $2}')"
if [ -z "$got" ]; then
  tail -n 40 "$log" >&2
  echo "the module set did not build, and not because of its hash" >&2
  exit 1
fi

# sed, not a patcher: the file has one vendorHash line and the hash is the
# only part of it that ever changes.
sed -i.bak "s|$current|$got|" "$file"
rm -f "$file.bak"

nix build .#default --no-link
echo "vendorHash is now $got, and the package builds."
