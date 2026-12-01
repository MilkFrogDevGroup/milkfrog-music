# Releasing

1. Commit pending work, bring main up to date with origin, and run `go test ./internal/...`. Others push to main too, so a release cut from a stale main leaves out their work:

   ```bash
   git pull --rebase origin main
   ```

2. Bump `version` in `mygo.json`, and add a `## 0.1.8` section at the top of `CHANGELOG.md` saying, in Chinese, what changed for people using the app since the last release (`git log v0.1.7..HEAD`, after the pull). Commit both in a commit titled just the version, e.g. `0.1.8`. MyGo's updater shows that section in the app's update window, and the release page takes it as its notes; `mygo build` fails without one.
3. Push main first, and tag only once that push has gone through. Pushing both at once still pushes the tag when main is rejected, and the tag starts a release build of a commit that isn't on main:

   ```bash
   git push origin main
   git tag v0.1.8
   git push origin v0.1.8
   ```

   If main is rejected, pull again, add what came in to the changelog, amend the version commit, test, and push main again before tagging. If a tag went up on the wrong commit anyway, cancel its run, then delete the tag and the draft it made before tagging again:

   ```bash
   git push origin :refs/tags/v0.1.8
   gh release delete v0.1.8 --yes
   ```

4. Pushing the tag also starts `.github/workflows/pages.yml`, which prerenders the website and publishes it to GitHub Pages at <https://music.naiwagroup.bond/>. Its download page links the release of the tag the run was started for, so a run that beats `release.yml` to the draft release keeps the previous version's files, and the deploy that publishing the draft triggers points the page at the new one:

   ```bash
   gh run list --workflow pages.yml -L1
   ```

   `.github/workflows/release.yml` builds macOS, Windows and Linux, ad hoc signed without a Developer ID or notarization, and uploads them to a draft release. The Linux job also builds Arch Linux packages (`.pkg.tar.zst`) for pacman. Wait for every job to pass:

   ```bash
   gh run watch "$(gh run list --workflow release.yml -L1 --json databaseId -q '.[0].databaseId')" --exit-status
   ```

   If a job fails, don't publish; fix it first. Verify that the Android APK and AAB ship the built-in YouTube runtime, without FFmpeg. Before publishing Android builds with this runtime, make the corresponding source and third-party notices available with the release (see [Android source tools](docs/android-source-tools.md)). For desktop distributions, ship the AAC decoder notices and provide the exact corresponding sources and build instructions (see [desktop audio notices](resources/Desktop-Audio-Notices.md)).

5. Publish the draft and mark it latest:

   ```bash
   gh release edit v0.1.8 --draft=false --latest
   ```

6. Check the update feed shows the new version:

   ```bash
   curl -sL https://github.com/MilkFrogDevGroup/milkfrog-music/releases/latest/download/update-darwin-arm64.json
   ```

## The speech recognition libraries

Podcast captions run sherpa-onnx, whose libraries the app downloads with the model from the `sherpa-onnx-<version>` release, not from the app's own. They only change with sherpa-onnx's version, in `scripts/sherpa`. Then pack them again, signing the macOS ones ad hoc, which is all the kernel asks for, commit the `internal/speech/natives.go` it writes, and upload them as a prerelease, which never becomes the latest that updates look for:

```bash
go run ./scripts/sherpa -sign - -out build/sherpa
gh release create sherpa-onnx-2.0.1 --prerelease --latest=false build/sherpa/*
```
