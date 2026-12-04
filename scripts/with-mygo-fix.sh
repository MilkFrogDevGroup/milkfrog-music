#!/usr/bin/env bash
# Apply the pinned MyGo fixes in an isolated Go workspace, never the module cache.
# Usage: scripts/with-mygo-fix.sh go test ./internal/...
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
module=github.com/egoist/mygo
pinned=v0.10.1-0.20261117192013-e88574c82acc
info="$(go list -m -f '{{.Version}}|{{.Dir}}|{{if .Replace}}replaced{{end}}' "$module")"
IFS='|' read -r version source replacement <<< "$info"
if [[ "$version" != "$pinned" || -n "$replacement" ]]; then
	printf 'MyGo patches require %s without a module replacement; found %s\n' "$pinned" "$info" >&2
	exit 1
fi
workspace="$(go env GOWORK)"
if [[ -n "$workspace" && "$workspace" != off ]]; then
	echo 'Run outside an existing Go workspace (GOWORK=off); this command creates an isolated workspace.' >&2
	exit 1
fi
if [[ -z "$source" ]]; then
	go mod download "$module"
	source="$(go list -m -f '{{.Dir}}' "$module")"
fi
work="$(mktemp -d "${TMPDIR:-/tmp}/milk-mygo.XXXXXXXX")"
# The module cache is read-only and cp keeps those modes: a copy thereof
# cannot be patched, and on Linux rm cannot empty its directories either.
cleanup() {
	chmod -R u+w "$work" 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT
cp -R "$source" "$work/mygo"
chmod -R u+w "$work/mygo"
for fix in mygo-touch-pointer.patch mygo-touch-fling.patch mygo-android-packaging.patch mygo-android-audio-output.patch; do
	patch --batch --fuzz=0 -s -d "$work/mygo" -p1 < "$root/patches/$fix"
done
export GOWORK="$work/go.work"
go work init "$root"
go work edit "-replace=$module=$work/mygo"
"$@"
