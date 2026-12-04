# Patches for the pinned MyGo

`mygo-touch-pointer.patch` targets only the MyGo version pinned in `go.mod`
(`v0.10.1-0.20261117192013-e88574c82acc`). It does not upgrade the framework.

MyGo's touch gesture recognizer consumes scroll events before `pointerMove`.
Scrolling therefore works, but `PointerPosition` and hover stay at touchdown.
The patch separates pointer observation from action delivery, updates observations
for consumed touch events, clears hover after release/cancellation, and preserves
the live position when a delayed press targets the original touchdown element.
Scroll cancellation must still prevent accidental clicks and drags.

`mygo-touch-fling.patch` backports upstream PR #2005, commit
`76516b5fda74700b93f8e70f94f242730410b782`, including its regression tests:
https://github.com/egoist/mygo/pull/2005

A finger that stops a fling can now continue scrolling without lifting. A tap
still only stops inertia, without clicking a song. The backport also retains
inertia across sub-millisecond frames whose float32 decay rounds to no movement.
It applies after the local pointer patch, so following the finger and resumed
scrolling work together without upgrading unrelated framework code.

`mygo-android-packaging.patch` keeps per-ABI APKs split and compresses native
libraries to keep the install download small. It is unrelated to touch handling.

`mygo-android-audio-output.patch` retries invalid or stalled `AudioTrack` output
instead of consuming the song into a silent fallback device. Short writes are
completed on the audio thread; a sustained stall triggers a reopen with bounded
backoff. No previously mixed samples are replayed after reopening, so a pause,
seek or song change during recovery takes effect. Other platforms keep the
original behavior.

Run patched builds/tests through:

```sh
scripts/with-mygo-fix.sh go test ./internal/...
scripts/with-mygo-fix.sh go test ./internal/app -run 'Test(TouchScrollFeedbackFollowsFinger|TouchContinuesAfterStoppingFling|DesktopHoverFeedbackFollowsPointer)' -count=5
scripts/with-mygo-fix.sh go test github.com/egoist/mygo/ui
scripts/with-mygo-fix.sh go test github.com/egoist/mygo/audio -run TestRetryOutput -count=5
scripts/android.sh build -platform android/arm64
```

The wrapper copies the pinned module into a temporary directory and creates an
isolated Go workspace for the command and its subprocesses. It never edits the
Go module cache, `go.mod`, or a sibling checkout; it removes its workspace on exit.
Go, Bash, and `patch` are required. An existing workspace/replacement is rejected
instead of silently changing which source is built. Android release CI uses this
wrapper too. Plain `go test` still tests the unpatched upstream dependency and the
touch regressions intentionally fail; use the wrapper until the pinned dependency
contains both fixes.

When upgrading MyGo, re-check both regressions and remove each patch once the
new pin contains its fix. Remove the wrapper once the Android packaging and
audio output fixes are also available upstream.
A version mismatch fails the build rather than applying a stale patch to a
different framework version.

Verification notes on 2026-11-24: both `TestMorphTakesOverWhereItIs` and
`TestPainterRichTextKeepsSpans` fail with the same results on the unmodified pinned
MyGo source (glyph count and allocation count, respectively). These unrelated
upstream baseline failures are not changed by this input patch.

`internal/island/TestWordSweepGeometry` failed on Linux, and only there: it shaped
a word alone and scaled that width by the ratio of the two font sizes, which holds
only where glyph advances scale exactly. It now shapes the word at the size the
line's words were shaped with. With that, the whole suite runs green on the Linux
runner, CGO off.

CI runs `go build ./...` and `go test ./internal/...` through this wrapper on every
pull request (`.github/workflows/test.yml`), and `main` requires that job's check,
`test`, before a pull request merges.
