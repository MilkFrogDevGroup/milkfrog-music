# Patches for the pinned MyGo

`mygo-touch-pointer.patch` targets only the MyGo version pinned in `go.mod`
(`v0.11.1`). It does not upgrade the framework.

MyGo's touch gesture recognizer consumes scroll events before `pointerMove`.
Scrolling therefore works, but `PointerPosition` and hover stay at touchdown.
The patch separates pointer observation from action delivery, updates
observations for consumed touch events, clears hover after release/cancellation,
and preserves the live position when a delayed press targets the original
touchdown element. Scroll cancellation must still prevent accidental clicks and
drags.

`mygo-touch-slider.patch` keeps a pressed slider in control of its touch sequence before an ancestor pager or edge swipe can claim it.

`mygo-android-audio-output.patch` retries invalid or stalled `AudioTrack` output
instead of consuming the song into a silent fallback device. Short writes are
completed on the audio thread; a sustained stall triggers a reopen with bounded
backoff. No previously mixed samples are replayed after reopening, so a pause,
seek or song change during recovery takes effect. Other platforms keep the
original behavior.

`mygo-first-mix.patch` provides a single-use playback ticket for actual audio frames (not URL lookup or preloading). `mygo-legacy-storage-permission.patch` limits legacy Android public-download write permission to API 28 and below.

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
instead of silently changing which source is built. Desktop and Android CI use this wrapper; Nix patches the vendored copy instead.
Plain `go test` does not have the first-mix API. Use the wrapper until the pinned
dependency includes the patches.

When upgrading MyGo, re-check both regressions and remove each patch once the
new pin contains its fix. Remove the wrapper once the patch list is empty.
A version mismatch fails the build rather than applying a stale patch to a
different framework version.

## Upstream since the patches were last rebased

The 0.10 pin carried three patches. `v0.11.1` contains two of them, so they are
gone:

- The fling backport (upstream PR #2005, `caught`/`swallow` in `ui/touch.go`
  and the sub-millisecond `flingStep` decay) ships in 0.11.
- The Android packaging patch is now configuration: `mygo build` passes the
  ABIs of the Go libraries it laid down as `mygoAbis`, which the Gradle template
  turns into `abiFilters`, and `android.extractNativeLibs` in `mygo.json` sets
  `useLegacyPackaging` so the Go library is compressed in the APK. See the
  `android` section of `mygo.json`.

The pointer patch is still needed: `ui/input.go` on `v0.11.1` (and on `main`
after it) returns early from consumed touch events without ever updating
`pointerX`/`pointerY`.

Verification for the `v0.11.1` rebase, 2026-12-03: the patch applies with
`--fuzz=0` to the pristine module, `scripts/with-mygo-fix.sh go build ./...`
and `go test ./internal/...` are green, and the three touch tests pass
`-count=5`. On the unpatched `v0.11.1`, `TestTouchContinuesAfterStoppingFling`
passes and `TestTouchScrollFeedbackFollowsFinger` fails at the first
`pointer did not follow finger` assertion, which is the regression this patch
still fixes.

### Native update notes

`mygo-updater-presentation.patch` passes the unmodified release Markdown and two
optional presentation callbacks to the native desktop window. The plugin still
owns checking, window activation, preferences, download, verification, install
and restart. The webview payload does not serialize raw Markdown. Release and
alpha builds use the patched SDK; an unpatched developer build retains the
stock desktop updater. Android owns its APK prompt and needs no frontend hook.
