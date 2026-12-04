#!/bin/sh
# Prints the version an alpha of this commit takes, and the stable tag it is
# built on top of, as version= and last= lines for $GITHUB_OUTPUT.
#
# The version is the patch after the last stable release, or mygo.json's
# version when that is already ahead of it, plus -alpha.<UTC timestamp>.<run>
# so that every build sorts above the one before it, and a release outranks
# every alpha under its base: the updater offers the highest version that is
# not a draft, and never one older than the app runs. The timestamp leads the
# prerelease and the run number only follows it, since run numbers restart
# when a workflow file is renamed, and a version that stepped back would leave
# the alphas that ran ahead of it never updating again.
#
# mygo.json in the repository keeps the stable version: a build rewrites its
# own copy of it, never this one, or release.yml's check of the tag against
# mygo.json would fail on the release after it.
set -eu
cd "$(dirname "$0")/.."

# A stable tag has no hyphen in its version: the alphas do.
stable=$(git tag -l 'v*' | grep -v -- '-' | sed 's/^v//' | sort -V | tail -1)
[ -n "${stable:-}" ] || stable=0.0.0
cfg=$(jq -r .version mygo.json)

if [ "$(printf '%s\n%s\n' "$stable" "$cfg" | sort -V | tail -1)" = "$cfg" ] && [ "$cfg" != "$stable" ]; then
	# The next release is already prepared for in mygo.json: the alphas take
	# its version, so the number users run during the alphas is the one the
	# release will be.
	base=$cfg
else
	base=$(echo "$stable" | awk -F. '{print $1"."$2"."$3+1}')
fi

printf 'version=%s-alpha.%s.%s\n' "$base" "$(date -u +%Y%m%d%H%M%S)" "${GITHUB_RUN_NUMBER:-0}"
printf 'last=v%s\n' "$stable"
