#!/usr/bin/env bash
# Runs mygo with the JDK its Android build wants.
#
# MyGo's Android template (Gradle 9.1, AGP 8.13) asks for a Java 17
# toolchain: on a Mac whose java is 26, `go tool mygo dev -platform
# android` fails with "What went wrong: 26.0.2.1" before it builds.
# Nix has the 17 it wants.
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

exec "$(dirname "${BASH_SOURCE[0]}")/with-mygo-fix.sh" go tool mygo "$@"
