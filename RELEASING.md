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

   Never put `[skip ci]` on the commit being tagged, in the subject or the
   body: GitHub matches the marker anywhere in the commit message and skips
   tag-triggered workflows for it as well, so `release.yml` and `pages.yml`
   never start. Keep `[skip ci]` on code pushes to main that should not build
   an alpha, then tag a later commit without it (a release commit touching
   only the paths `alpha.yml` ignores, such as `CHANGELOG.md` or `mygo.json`).

4. Pushing the tag also starts `.github/workflows/pages.yml`, which prerenders the website and publishes it to GitHub Pages at <https://music.naiwagroup.bond/>. Its download page links the release of the tag the run was started for, so a run that beats `release.yml` to the draft release keeps the previous version's files, and the deploy that publishing the draft triggers points the page at the new one:

   ```bash
   gh run list --workflow pages.yml -L1
   ```

   `.github/workflows/release.yml` builds macOS, Windows and Linux, ad hoc signed without a Developer ID or notarization, and uploads them to a draft release. The Linux job also builds Arch Linux packages (`.pkg.tar.zst`) for pacman. Wait for every job to pass:

   ```bash
   gh run watch "$(gh run list --workflow release.yml -L1 --json databaseId -q '.[0].databaseId')" --exit-status
   ```

   If a job fails, don't publish; fix it first. Verify that the Android APKs and AAB do not ship YouTube tooling and that only the app itself is uploaded.

5. Publish the draft and mark it latest:

   ```bash
   gh release edit v0.1.8 --draft=false --latest
   ```

6. AUR needs nothing here: publishing the draft fires the release's `published` event, and the `AUR` workflow (`.github/workflows/aur.yml`) takes the Arch package's checksums, regenerates `.SRCINFO`, pushes them to the `milkfrog-music-bin` package, and commits that mirror back to main. Watch it finish:

   ```bash
   gh run watch "$(gh run list --workflow aur.yml -L1 --json databaseId -q '.[0].databaseId')" --exit-status
   ```

   That order is what makes it safe: a draft's files answer 404 without a token, so a PKGBUILD pointing at one would leave `yay -S milkfrog-music-bin` broken until step 5 ran. If the push failed, a rerun with the version does the same steps by hand, as does `./scripts/arch/aur/update.sh 0.1.8 --push` locally:

   ```bash
   gh workflow run aur.yml -f version=0.1.8
   ```

   Both need the `AUR_SSH_PRIVATE_KEY` secret: an SSH key registered at <https://aur.archlinux.org>, from an account whose email is verified, which AUR checks on push and not on login. A package that changed only its packaging, with no new release, is `pkgrel=2` in `scripts/arch/aur/milkfrog-music-bin/PKGBUILD` and a rerun of the same command.

7. Check the update feed shows the new version:

   ```bash
   curl -sL https://github.com/MilkFrogDevGroup/milkfrog-music/releases/latest/download/update-darwin-arm64.json
   ```

## The alpha channel

Every push to main builds an alpha of it through `.github/workflows/alpha.yml`, and publishes that build as a GitHub prerelease within minutes, without anyone here doing anything. A listener who turns on 设置 → 更新 → 阿尔法更新渠道 is offered them. On a desktop the updater is a plugin whose `SetPrereleases` makes it read the highest version of the releases that are not drafts; a phone has no updater of that kind, so its own check reads the same list and offers the APK of its ABI. Neither offers a version older than the app runs, Turning the channel off leaves the app on its alpha until a release newer than it comes, since updates only move forward.

The version is the patch after the last stable tag, or `mygo.json`'s version when a release has prepared it already, plus `-alpha.<UTC timestamp>.<run>`: `v0.3.4-alpha.20261203065242.142`. The timestamp leads and the run number follows because run numbers restart when a workflow file is renamed, and a version that stepped back would leave the alphas ahead of it never updating again. `scripts/alpha-version.sh` computes it; `mygo.json` in the repository keeps the stable version, and a build rewrites only its own copy, or the version check of `release.yml` would fail on the release that follows.

The notes of an alpha are the commits since the last stable tag (`scripts/alpha-notes.sh`), which the build puts in a `CHANGELOG.md` section that `mygo build` reads, and the release page shows the same text. Only the newest alpha is kept: the job after a build publishes deletes the one before it, tag and all, so the channel is one release rather than a pile. Deltas are off for alphas; a prerelease's tag keeps `release.yml` (`v*` without a hyphen) and `pages.yml` (a prerelease's `published` event) from touching the stable flow.

Run one by hand, or after changing the workflow:

```bash
gh workflow run alpha.yml
gh run watch "$(gh run list --workflow alpha.yml -L1 --json databaseId -q '.[0].databaseId')" --exit-status
```

Then check that the prerelease answers with its own version, which is the feed the apps read:

```bash
curl -sL https://github.com/MilkFrogDevGroup/milkfrog-music/releases/download/$(gh release list -L1 --json tagName -q '.[0].tagName')/update-darwin-arm64.json
```

## The speech recognition libraries

Podcast captions run sherpa-onnx, whose libraries the app downloads with the model from the `sherpa-onnx-<version>` release, not from the app's own. They only change with sherpa-onnx's version, in `scripts/sherpa`. Then pack them again, signing the macOS ones ad hoc, which is all the kernel asks for, commit the `internal/speech/natives.go` it writes, and upload them as a prerelease, which never becomes the latest that updates look for:

```bash
go run ./scripts/sherpa -sign - -out build/sherpa
gh release create sherpa-onnx-2.0.1 --prerelease --latest=false build/sherpa/*
```
