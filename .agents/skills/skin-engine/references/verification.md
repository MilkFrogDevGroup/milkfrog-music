# Verification

The wrapper is the CI path. A plain `go test` uses the published MyGo without `patches/` and fails the touch tests on purpose.

## Commands

```bash
# Fast, focused contracts.
scripts/with-mygo-fix.sh go test ./internal/skin/... -count=1

# Behavior and matrix; repeat UI tests.
scripts/with-mygo-fix.sh go test ./internal/app -run 'TestSkinMatrix|TestDesktopTheme|TestMilkTheme|TestNoSkinChecksInApp' -count=5

# Everything before a commit.
scripts/with-mygo-fix.sh go test ./internal/... -count=1

# Build and hygiene.
scripts/with-mygo-fix.sh go build ./...
gofmt -l .
git diff --check
```

For a visual review:

```bash
rm -rf /tmp/mf-frames
NM_FRAMES=/tmp/mf-frames scripts/with-mygo-fix.sh go test ./internal/app \
  -run 'TestSkinMatrix|TestDesktopMilkFrames' -count=1
```

- Matrix tests still run without `NM_FRAMES`; they only skip writing PNGs.
- `TestDesktopMilkFrames` skips entirely without `NM_FRAMES`.
- Compare against a baseline directory with `shasum -a 256` or `cmp`; inspect changed PNGs instead of trusting a count alone.

## What the tests protect

### Contracts — `internal/skin`

| Test | Protects |
|---|---|
| `TestSkinTextContrast` | body/muted/sheet/accent text stays readable in every skin, both appearances |
| `TestSkinFocusRingIsVisible` | focus ring width and 3:1 contrast against page/sheet |
| `TestStyleMergesEveryPart` | all 40 non-optional style slots survive merge (`Brand` optional) |
| `TestPagesMergeEveryPage` | every page renderer survives `MergePages` |
| `TestShellMergesEverySize` | every shell measure/color survives `MergeShell` |
| `TestTokensOnlySkinFallsBackToClassic` | a token-only skin still gets classic parts, pages and shell |
| `TestTokensApplyPaintsTheme` | token application writes the theme |
| `TestRolesResolveFromLegacy`, `TestRolesFillLegacyTokens`, `TestRoleOverridesLegacyAlias` | role/legacy pairing and precedence |
| `TestSurfaceElevationTints` | `SurfaceAt` follows elevation |
| `TestAbilitiesFallBackThroughMaterials`, `TestAbilitiesTakeAccentAndFont` | capability fallback order, dynamic accent, font matching |
| `TestArrangeFlows` | grid/shelf/list layout primitives |
| `TestColumnsFoldsWhenNarrow` | narrow pages become one column |

Run the package after touching tokens, capabilities, merge, layout, type, shape or motion.

### App behavior and matrix — `internal/app`

| Test | Protects |
|---|---|
| `TestDesktopThemeSelection` | switching skin repaints both windows; does not change appearance, queue or progress |
| `TestDesktopThemeAppearance` | appearance and skin are independent axes; milk follows system light/dark |
| `TestDesktopThemeControls` | favorite/play/space behavior is the same in both skins |
| `TestMilkThemeSelection` | phone skin persists; does not touch playback or appearance |
| `TestPhoneNativeKeepsPlatformAccent` | a material-keeping phone skin keeps the platform accent |
| `TestNoSkinChecksInApp` | no `milkTheme`, `skinLabel`, or `"milk"` in non-test app files |
| `TestDesktopThemeIdleFrameBudget` | neither skin asks for extra idle frames |
| `TestSkinMatrixHome` | every registered skin draws home at 1200/600, light/dark, without a blank frame |
| `TestSkinMatrixEdges` | empty search with a long query; empty and long-text states |
| `TestSkinMatrixCatalog` | search results, artist, album, user, podcast, podcast list |
| `TestSkinMatrixPages` | charts, daily, FM, playlist, mine, settings |
| `TestSkinMatrixPhoneRadio` | phone radio |
| `TestSkinMatrixPhoneSettings` | phone settings |
| `TestSkinMatrixAccessibility` | every focusable desktop home/search/settings control has a name |
| `TestSkinMatrixKeyboard` | Tab/Shift+Tab traversal |
| `TestSkinMatrixPhoneAccessibility` | phone home names and Tab |
| `TestDesktopMilkFrames` | visual review frames (home, charts, playlist, album, artist, daily, fm, settings, volume, nowplaying, native) |

The matrix iterates `skin.All()`; a newly registered skin is covered without editing the test. Add a page case when a page is new; add a phone case when a phone page is new.

## Test rules

Follow `AGENTS.md`:

- Test behavior, not labels or default row order. A test that repeats the view or fails on a harmless rewording is noise.
- Build views with `ui.NewTester`; set up the app with `newTestApp` (or `catalogApp` for catalog data). Find by accessibility label; click, press, key, then assert app state.
- Replace network/clipboard through package variables and restore with `defer`.
- Start each test with one sentence naming the behavior.
- Run a new UI test with `-count=5`. Fix or delete a flaky test; do not retry.
- Check pixels only for coverage or a regression, not for typography.
- Use `ui.TesterOptions{Now: ...}` when a frame comparison would otherwise depend on the wall clock. `FramePending` ignores `After`/`Painter.After`.

## Checklist by change

### New Style slot

- [ ] typed data struct (no callbacks)
- [ ] `Style` field
- [ ] `classic.Default()`
- [ ] `skin.Merge`
- [ ] `TestStyleMergesEveryPart` list
- [ ] app call through `styleOf()`
- [ ] label/key/action handled
- [ ] behavior test if interactive

### New page

- [ ] `scene` type (or extend one)
- [ ] `Pages` field
- [ ] `skin.MergePages`
- [ ] `classic.DefaultPages()`
- [ ] classic renderer
- [ ] app scene builder + thin page
- [ ] matrix case
- [ ] docs progress

### New skin

- [ ] package with unique `ID`
- [ ] `Light`/`Dark` tokens (dark has `Dark: true`)
- [ ] partial `Style`/`Pages` only
- [ ] `Shell.Window`/`SettingsWindow` if it paints surfaces
- [ ] `init()` `Register`
- [ ] blank import in app (and registry tests)
- [ ] contract tests and matrix pass
- [ ] settings picker shows it; selecting it persists per layout
- [ ] docs mention it if it is a reference skin

### Token or capability change

- [ ] contrast/focus tests pass
- [ ] matrix frames light/dark
- [ ] no hardcoded colors added
- [ ] capability fallback checked on Solid and Blurred platforms

### Layout or page-frame change

- [ ] wide and narrow (1200/600) matrix
- [ ] phone matrix and safe area
- [ ] `Page.MarkStart`/`MarkEnd` still fire
- [ ] no window-size math in a part
- [ ] idle frame budget still passes

## Before commit

```bash
scripts/with-mygo-fix.sh go test ./internal/... -count=1
scripts/with-mygo-fix.sh go build ./...
gofmt -l .
git diff --check
```

Update this skill's references when the contract, a migrated page, or the test suite changes. State the actual test timings only if you reran the full suite; do not copy an old number.

Do not commit or push unless the operator asks. Do not rewrite visual baselines just to make a diff disappear; inspect the image first.
