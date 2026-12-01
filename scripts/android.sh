#!/usr/bin/env bash
# Runs mygo with the JDK its Android build wants.
#
# The Gradle in MyGo's Android template is 8.14, which will not run on a
# newer Java than 24, and it asks for a Java 17 toolchain: on a Mac whose
# java is 26, `go tool mygo dev -platform android` fails with
# "What went wrong: 26.0.2.1". Nix has the 17 it wants.
#
#   scripts/android.sh dev -platform android
#   scripts/android.sh build -platform android/arm64
set -euo pipefail

if [ -z "${JAVA_HOME:-}" ]; then
	JAVA_HOME="$(nix build nixpkgs#jdk17 --no-link --print-out-paths | tail -n1)"
	export JAVA_HOME
fi

export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"

# The upload key's passwords, which mygo.json's android.keystore needs: the
# key is signed in with them on a release build, and left out of git.
if [ -f android/keystore.env ]; then
	set -a
	. android/keystore.env
	set +a
fi

scripts="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MILKFROG_ANDROID_TOOLS_DIR="$(mktemp -d "${TMPDIR:-/tmp}/milkfrog-android-tools.XXXXXXXX")"
export MILKFROG_ANDROID_TOOLS_DIR
trap 'rm -rf "$MILKFROG_ANDROID_TOOLS_DIR"' EXIT
tool_args=("$MILKFROG_ANDROID_TOOLS_DIR")
if [[ "${MILKFROG_EXPERIMENTAL_EJS_CACHE:-}" == 1 ]]; then
	tool_args+=(--experimental-ejs-cache)
fi
python3 "$scripts/android-source-tools.py" "${tool_args[@]}"
"$scripts/with-mygo-fix.sh" go tool mygo "$@"
