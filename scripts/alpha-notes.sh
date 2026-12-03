#!/bin/sh
# Prints what changed since the stable tag $1, as an alpha's notes: the
# release page takes them as its body, and the build puts them in the
# CHANGELOG section mygo build reads for the update manifests.
#
# Every alpha carries the whole range since the last release, not just the
# commits of the build, because only the newest alpha is kept on the release
# page: what it says is everything a user of the last stable version is
# getting.
set -eu
cd "$(dirname "$0")/.."

last=${1:?usage: scripts/alpha-notes.sh <stable tag>}
[ "$(git rev-parse --verify "$last^{commit}" 2>/dev/null)" ] || {
	echo "no such tag: $last" >&2
	exit 1
}
notes=$(git log --no-merges --pretty='- %s (%h)' "$last..HEAD" || true)
[ -n "$notes" ] || notes='- 没有新的提交标题'
printf '%s\n' "$notes"
